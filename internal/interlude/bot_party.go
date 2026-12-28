//go:build botworldtest

package interlude

import (
	pop "l2solo/internal/bots/population"
	"strconv"
	"time"
)

// Only for bot sessions exclusively owned by one world loop. Never attach
// network sessions: their play state belongs to their connection goroutine.
type botParty struct {
	roster     pop.Party
	members    map[int64]*play
	anchor     int64
	assembling map[int64]bool
}

// Accept only a fully resolved, learned rank. Do not guess missing values
// from the skill ID or interpret a table reference as the first rank.
func supportRank(d skillDefinition) (int, bool) {
	r, err := strconv.ParseInt(d.RawRange, 10, 32)
	if err != nil || r <= 0 || d.DisplayLevel <= 0 || d.Cost <= 0 || d.Initial != 0 || d.Hit <= 0 || d.Delay <= 0 || d.Attack != nil || d.Modifier != nil {
		return 0, false
	}
	if d.Ranks != "" {
		count, e := strconv.ParseInt(d.Ranks, 10, 32)
		if e != nil || count < int64(d.DisplayLevel) {
			return 0, false
		}
	}
	switch d.ID {
	case 1011:
		return int(r), finitePositive(d.Bonus)
	case 1016:
		return int(r), d.Bonus >= 0 && d.Bonus <= 100
	default:
		return 0, false
	}
}
func (p botParty) view(now time.Time) pop.FightView {
	v := pop.FightView{}
	for _, b := range p.roster {
		s := p.members[b.ID]
		if s == nil || s.game != p.members[p.roster[0].ID].game || !s.inside || s.actor == nil || int64(s.actor.id) != b.ID {
			return nil
		}
		t, _, _ := s.attributes()
		c := s.selected
		f := pop.PartyFighter{HP: s.health, MaxHP: t.hp, MP: float64(s.mp), MaxMP: t.mp, X: float64(c.PosX), Y: float64(c.PosY), Z: float64(c.PosZ), CombatBlocked: len(s.pending) > 0 || len(s.move.path) > 0 || now.Before(s.ready)}
		for _, d := range t.skills {
			r, ok := supportRank(d)
			if !ok {
				continue
			}
			a := pop.PartySkill{ID: int(d.ID), Level: int(d.DisplayLevel), Power: d.Bonus, MP: float64(d.Cost), Range: float64(r), ReadyAt: s.skillReuse[d.ID].UnixMilli(), ReuseMS: int64(d.Delay)}
			switch d.ID {
			case 1011:
				a.Kind, a.Target = "heal", "friendly"
			case 1016:
				a.Kind, a.Target = "resurrect", "corpse_player"
			default:
				continue
			}
			f.Skills = append(f.Skills, a)
		}
		v[b.ID] = f
	}
	return v
}

func (p botParty) support(now time.Time, cast pop.PartyCast, hp float64) error {
	s, to := p.members[cast.Caster], p.members[cast.Target]
	if s == nil || to == nil || s.game != to.game || s.game.geo == nil {
		return nil
	}
	actor, recipient := s.actor, to.actor
	t, _, _ := s.attributes()
	for _, d := range t.skills {
		if int(d.ID) != cast.Skill || (d.ID != 1011 && d.ID != 1016) {
			continue
		}
		reach, ok := supportRank(d)
		if !ok || (d.ID == 1016 && !finitePositive(hp)) {
			return nil
		}
		valid := func() bool {
			if p.members[cast.Caster] != s || p.members[cast.Target] != to || !s.inside || !to.inside || s.actor != actor || to.actor != recipient {
				return false
			}
			if s.health <= 0 || s.mp < d.Cost || (d.ID == 1016) != (to.health == 0) {
				return false
			}
			from, dest := position(s.selected), position(to.selected)
			return distance3(from, dest) <= float64(reach) && s.game.geo.canSeeTarget(from, dest)
		}
		if !valid() || len(s.pending) > 0 || now.Before(s.ready) || now.Before(s.skillReuse[d.ID]) {
			return nil
		}
		if err := s.stopAttack(); err != nil {
			return err
		}
		if len(s.move.path) > 0 {
			if err := s.send(s.stopMoving()); err != nil {
				return err
			}
			s.closingOn, s.closingSpell = nil, nil
		}
		c := to.selected
		s.target = c.ObjectID
		s.ready = now.Add(time.Duration(d.Hit) * time.Millisecond)
		s.pending = []impact{{heal: &d, at: s.ready, support: func(at time.Time) error {
			if !valid() || s.target != recipient.id {
				return nil
			}
			target, _, _ := to.attributes()
			if d.ID == 1016 {
				s.mp -= d.Cost
				to.restoreLife(min(hp, target.hp), target.level)
				if err := to.send(packet{7}.ints(recipient.id), to.info()); err != nil {
					return err
				}
			} else {
				if err := s.applyHeal(to, t, target.hp, &d, false); err != nil {
					return err
				}
			}
			s.startReuse(d.ID, at, d.Delay)
			if err := to.send(to.vitals()); err != nil {
				return err
			}
			return s.send(packet{0x76}.ints(actor.id, d.ID, d.DisplayLevel, 1, recipient.id), s.mana())
		}}}
		return s.send(packet{0x29}.ints(actor.id, recipient.id, c.PosX, c.PosY, c.PosZ, 0), packet{0x48}.ints(actor.id, recipient.id, d.ID, d.DisplayLevel, d.Hit, d.Delay, s.selected.PosX, s.selected.PosY, s.selected.PosZ, 0, c.PosX, c.PosY, c.PosZ))
	}
	return nil
}

// Decide once per world pulse, after session ticks. Movement, attacks and
// town restarts go through play.process. Support impacts run in play.tick.
func (p *botParty) step(now time.Time) error {
	v := p.view(now)
	if len(v) == 0 {
		return nil
	}
	var leader *play
	var tank int64
	for _, b := range p.roster {
		s := p.members[b.ID]
		if len(s.pending) > 0 && s.pending[0].support != nil {
			return nil
		}
		if b.Role == "tank" {
			tank = b.ID
		}
		if (leader == nil || p.anchor == b.ID) && s.health > 0 {
			leader = s
		}
	}
	if leader != nil {
		p.anchor = int64(leader.actor.id)
	}
	// An in-range resurrection can interrupt regroup movement. Keep the
	// original movement block for ordinary healing and attacks.
	revival := v
	for _, b := range p.roster {
		if v[b.ID].HP > 0 {
			continue
		}
		revival = make(pop.FightView, len(v))
		for id, f := range v {
			s := p.members[id]
			if len(s.move.path) > 0 && len(s.pending) == 0 && !now.Before(s.ready) {
				f.CombatBlocked = false
			}
			revival[id] = f
		}
		break
	}
	if plan, ok := p.roster.Revival(revival, "world", now.UnixMilli()); ok {
		if err := p.support(now, plan.PartyCast, plan.RestoredHP); err != nil || len(p.members[plan.Caster].pending) > 0 {
			return err
		}
	}
	for _, b := range p.roster {
		s := p.members[b.ID]
		if s.health <= 0 {
			return s.process(s.ctx, packet{0x6d}.ints(0))
		}
	}
	for _, b := range p.roster {
		if cast := p.roster.Heal(v, b.ID, tank, now.UnixMilli()); cast.Skill != 0 {
			if err := p.support(now, cast, 0); err != nil || len(p.members[cast.Caster].pending) > 0 {
				return err
			}
		}
	}
	at := position(leader.selected)
	var focus *npc
	var best float64
	for _, n := range leader.visible {
		if !n.monster() || n.health(now, 0) <= 0 {
			continue
		}
		common := true
		for _, b := range p.roster {
			if p.members[b.ID].visible[n.id] != n {
				common = false
				break
			}
		}
		dist := distance3(at, n.location())
		if common && (focus == nil || dist < best || dist == best && n.id < focus.id) {
			focus, best = n, dist
		}
	}
	for _, b := range p.roster {
		s := p.members[b.ID]
		if v[b.ID].CombatBlocked {
			continue
		}
		from := position(s.selected)
		distance := distance3(from, at)
		if distance <= 16 {
			delete(p.assembling, b.ID)
		}
		if distance > 100 || p.assembling[b.ID] {
			if err := s.process(s.ctx, packet{1}.ints(at.x, at.y, at.z, from.x, from.y, from.z, 1)); err != nil {
				return err
			}
			continue
		}
		if focus == nil {
			continue
		}
		click := packet{4}.ints(focus.id, 0, 0, 0).bytes(0)
		if s.target != focus.id {
			if err := s.process(s.ctx, click); err != nil {
				return err
			}
		}
		if b.Role != "healer" && s.target == focus.id && s.auto == nil {
			if err := s.process(s.ctx, click); err != nil {
				return err
			}
		}
	}
	return nil
}
