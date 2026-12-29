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
	incomeBias                func(int32, int32, int32) float64
	live                      bool
	roster                    pop.Party
	members                   map[int64]*play
	anchor                    int64
	assembling                map[int64]bool
	resting                   bool
	focus                     *npc
	escape                    *point
	checkRoute                time.Time
	lastRescuer               int32
	danger                    point
	recoverUntil, searchAfter time.Time
	camp                      *npc
	// Private scratch space for one synchronous decision, never captured by impacts.
	fighters pop.FightView
	vitals   map[int64]pop.Recovery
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
func (p *botParty) view(now time.Time) pop.FightView {
	if len(p.fighters) != len(p.roster) {
		p.fighters = make(pop.FightView, len(p.roster))
		p.vitals = make(map[int64]pop.Recovery, len(p.roster))
	}
	v := p.fighters
	for _, b := range p.roster {
		s := p.members[b.ID]
		if s == nil || s.game != p.members[p.roster[0].ID].game || !s.inside || s.actor == nil || int64(s.actor.id) != b.ID {
			return nil
		}
		// Level and training determine max HP/MP and learned skills.
		// Equipment and stance calculations are needed at cast time.
		t := s.base()
		c := s.selected
		f := pop.PartyFighter{Skills: v[b.ID].Skills[:0], HP: s.health, MaxHP: t.hp, MP: float64(s.mp), MaxMP: t.mp, X: float64(c.PosX), Y: float64(c.PosY), Z: float64(c.PosZ), CombatBlocked: len(s.pending) > 0 || len(s.move.path) > 0 || now.Before(s.ready)}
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
	return p.supportMember(now, cast, hp, p.members)
}

func (p botParty) supportMember(now time.Time, cast pop.PartyCast, hp float64, recipients map[int64]*play) error {
	s, to := p.members[cast.Caster], recipients[cast.Target]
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
			if p.live && (actor.roster() == nil || actor.roster() != recipient.roster()) {
				return false
			}
			if p.members[cast.Caster] != s || recipients[cast.Target] != to || !s.inside || !to.inside || s.actor != actor || to.actor != recipient {
				return false
			}
			if s.health <= 0 || s.mp < d.Cost || (d.ID == 1016) != (to.health == 0) || (s != to && supportDanger(s, t.hp)) {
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
			s.startReuse(d.ID, d.DisplayLevel, at, d.Delay)
			if err := to.send(to.vitals()); err != nil {
				return err
			}
			return s.send(packet{0x76}.ints(actor.id, d.ID, d.DisplayLevel, 1, recipient.id), s.mana())
		}}}
		return s.send(packet{0x29}.ints(actor.id, recipient.id, c.PosX, c.PosY, c.PosZ, 0), packet{0x48}.ints(actor.id, recipient.id, d.ID, d.DisplayLevel, d.Hit, d.Delay, s.selected.PosX, s.selected.PosY, s.selected.PosZ, 0, c.PosX, c.PosY, c.PosZ))
	}
	return nil
}

func (s *play) emergencyPotion(now time.Time, maxHP float64) error {
	if s.health > 0 && s.health < .25*maxHP && len(s.pending) == 0 && s.potion.next.IsZero() && !now.Before(s.potion.ready) {
		for _, item := range s.bag() {
			if item.ItemID == 1060 && item.def.potion != nil && item.Quantity > 0 {
				return s.process(s.ctx, packet{0x14}.ints(item.ObjectID, 0))
			}
		}
	}
	return nil
}

// Read the server's actual hate list. A selected NPC alone is not aggro.
func botEnemy(n *npc) *participant {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 {
		return nil
	}
	return n.enemy()
}

func supportDanger(s *play, maxHP float64) bool {
	if s.health > maxHP*.35 {
		return false
	}
	for _, n := range s.visible {
		if !n.monster() {
			continue
		}
		n.mu.Lock()
		danger := n.hp > 0 && (n.victim == s.actor || n.enemy() == s.actor)
		n.mu.Unlock()
		if danger {
			return true
		}
	}
	return false
}

func (p *botParty) ready(v pop.FightView, at point) bool {
	vitals := p.vitals
	together := true
	for _, b := range p.roster {
		id := b.ID
		f := v[id]
		dist := distance3(at, position(p.members[id].selected))
		if dist > 100 || p.assembling[id] && dist > 16 {
			together = false
		}
		vitals[id] = pop.Recovery{HP: f.HP, MaxHP: f.MaxHP, MP: f.MP, MaxMP: f.MaxMP, Resting: p.resting}
	}
	p.resting = p.roster.Readiness(vitals) == "rest"
	return together && !p.resting
}

// Movement requests use the session handler, then follow the owner's
// clock, including during accelerated recovery and regrouping tests.
func (s *play) partyMove(now time.Time, dest point) error {
	from := position(s.selected)
	if err := s.process(s.ctx, packet{1}.ints(dest.x, dest.y, dest.z, from.x, from.y, from.z, 1)); err != nil {
		return err
	}
	if len(s.move.path) > 0 {
		s.move.start = now
	}
	return nil
}

func (s *play) engage(now time.Time, focus *npc, attack bool) error {
	click := packet{4}.ints(focus.id, 0, 0, 0).bytes(0)
	if s.target != focus.id {
		if err := s.action(click, now); err != nil {
			return err
		}
	}
	if attack && s.target == focus.id && s.auto == nil && s.closingOn == nil {
		return s.action(click, now)
	}
	return nil
}

// Only start a solo pull against an ordinary, reachable monster. Leave
// raids, quest summons and existing engagements to their current owners.
func (s *play) soloCandidate(candidate huntTarget, from point) bool {
	n := candidate.n
	if !ordinaryHuntMob(n) || s.game.geo == nil {
		return false
	}
	if enemy := candidate.enemy; enemy != nil && enemy != s.actor {
		r := s.actor.roster()
		if r == nil || enemy.roster() != r {
			return false
		}
	}
	if distance3(from, candidate.at) <= float64(s.base().reach) && s.game.geo.canSeeTarget(from, candidate.at) {
		return true
	}
	path := s.game.geo.destinations(from, candidate.at)
	return len(path) > 0 && distance3(path[len(path)-1], candidate.at) <= float64(s.base().reach)+n.data.Radius.Value
}

// Decide once per world pulse, after session ticks. Movement, attacks and
// town restarts go through play.process. Support impacts run in play.tick.
func (p *botParty) step(now time.Time) error {
	return p.hunt(now, nil)
}

func (p *botParty) hunt(now time.Time, claims map[*npc]*botParty) error {
	return p.choose(now, claims, nil)
}

// Only valid for the decision phase after all impacts have settled.
type huntTarget struct {
	n     *npc
	at    point
	enemy *participant
}
type huntCells map[point][]huntTarget

func (p *botParty) choose(now time.Time, claims map[*npc]*botParty, nearby huntCells) error {
	return p.chooseView(now, claims, nearby, p.view(now))
}

func (p *botParty) chooseView(now time.Time, claims map[*npc]*botParty, nearby huntCells, v pop.FightView) error {
	if len(v) == 0 {
		return nil
	}
	var leader *play
	var tank int64
	for _, b := range p.roster {
		s := p.members[b.ID]
		if len(s.pending) > 0 && s.pending[0].support != nil {
			if s.target != s.actor.id && supportDanger(s, v[b.ID].MaxHP) {
				if err := s.process(s.ctx, packet{0x37}.short(0)); err != nil {
					return err
				}
			} else {
				return nil
			}
		}
		if err := s.emergencyPotion(now, v[b.ID].MaxHP); err != nil {
			return err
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
	var revival pop.FightView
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
	if revival != nil {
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
	}
	for _, b := range p.roster {
		if p.live || len(v[b.ID].Skills) == 0 {
			continue
		}
		if cast := p.roster.Heal(v, b.ID, tank, now.UnixMilli()); cast.Skill != 0 {
			// Keep the party mana reserve for emergencies.
			f := v[b.ID]
			preserve := false
			for _, a := range f.Skills {
				if a.ID == cast.Skill && f.MP-a.MP < .18*f.MaxMP && v[cast.Target].HP > .30*v[cast.Target].MaxHP {
					preserve = true
					break
				}
			}
			if preserve || p.resting && v[cast.Target].HP > .30*v[cast.Target].MaxHP {
				continue
			}
			if err := p.support(now, cast, 0); err != nil || len(p.members[cast.Caster].pending) > 0 {
				return err
			}
		}
	}
	at := position(leader.selected)
	canPull := p.ready(v, at)
	var focus *npc
	var best float64
	const campRadius = 200
	var camp *npc
	var nearest float64
	targets := nearby[leader.cell]
	if nearby == nil {
		for _, n := range leader.visible {
			if n.monster() && n.health(now, 0) > 0 {
				targets = append(targets, huntTarget{n, n.location(), botEnemy(n)})
			}
		}
	}
	// Keep an existing common target even during recovery. Verify its
	// presence in the supplied snapshot (which can be a restricted view).
	common := func(n *npc) bool {
		for _, b := range p.roster {
			if p.members[b.ID].visible[n.id] != n {
				return false
			}
		}
		return true
	}
	if p.focus != nil && common(p.focus) {
		for i := range targets {
			if targets[i].n == p.focus {
				focus = p.focus
				break
			}
		}
	}
	if focus == nil && canPull {
		for _, candidate := range targets {
			n := candidate.n
			dist := distance3(at, candidate.at)
			if p.incomeBias != nil && n.data != nil {
				dist /= p.incomeBias(leader.actor.id, leader.base().level, n.data.ID)
			}
			// With a free candidate, a farther camp cannot affect the result.
			if focus != nil && (dist > best || dist == best && n.id >= focus.id) {
				continue
			}
			if claims != nil {
				if claims[n] != nil {
					if focus == nil && (camp == nil || dist < nearest || dist == nearest && n.id < camp.id) && common(n) {
						camp, nearest = n, dist
					}
					continue
				}
				if enemy := candidate.enemy; enemy != nil && !p.ally(enemy) {
					continue
				}
			}
			if leader.writes != nil && leader.writes.solo != nil && !leader.soloCandidate(candidate, at) {
				continue
			}
			if common(n) {
				focus, best = n, dist
			}
		}
	}
	// Prefer a free spawn. When all are busy, follow the closest camp
	// without taking a reservation away from a party already in combat.
	if focus != nil && focus != p.focus {
		camp, nearest = focus, best
	}
	if camp != nil && p.incomeBias != nil {
		nearest = distance3(at, camp.location())
	}
	if claims != nil && camp != nil && nearest > campRadius && (focus == nil || focus != p.focus) {
		p.focus = nil
		dest := camp.location()
		for _, b := range p.roster {
			if v[b.ID].CombatBlocked {
				return nil
			}
		}
		for _, b := range p.roster {
			s := p.members[b.ID]
			if err := s.partyMove(now, dest); err != nil {
				return err
			}
		}
		return nil
	}
	var defender *participant
	if focus != nil {
		defender = botEnemy(focus)
	}
	p.focus = focus
	// A guest may draw aggro after the tank opens. Keep assisting that pull.
	assistReady := tank != 0 && (defender == p.members[tank].actor || p.live && defender != nil && p.members[int64(defender.id)] == nil && p.ally(defender))
	for _, b := range p.roster {
		s := p.members[b.ID]
		assist := b.Role == "dps" && tank != 0
		if assist && s.auto != nil && (focus == nil || s.auto != focus || !assistReady) {
			if err := s.stopAttack(); err != nil {
				return err
			}
		}
		if v[b.ID].CombatBlocked {
			continue
		}
		from := position(s.selected)
		distance := distance3(from, at)
		if distance <= 16 {
			delete(p.assembling, b.ID)
		}
		if distance > 100 || p.assembling[b.ID] {
			if err := s.partyMove(now, at); err != nil {
				return err
			}
			continue
		}
		if focus == nil {
			continue
		}
		if s.target == focus.id && (b.Role == "healer" || s.auto != nil || s.closingOn != nil || assist && !assistReady) {
			continue
		}
		attack := b.Role != "healer" && (!assist || assistReady)
		if err := s.engage(now, focus, attack); err != nil {
			return err
		}
	}
	return nil
}

func ordinaryHuntMob(n *npc) bool {
	return n != nil && n.data != nil && n.data.Type == "Monster" && n.raid == nil && !n.castleGuard && !n.castleTower && n.dwarfOwner == 0
}

func (p *botParty) ally(a *participant) bool {
	if s := p.members[int64(a.id)]; s != nil {
		return s.actor == a
	}
	if !p.live {
		return false
	}
	leader := p.members[p.roster[0].ID].actor
	r := leader.roster()
	return r != nil && a.roster() == r
}
