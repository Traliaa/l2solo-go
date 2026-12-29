//go:build localdev && botworldtest

package interlude

import (
	"time"

	pop "l2solo/internal/bots/population"
)

// Use the enemy selected by each NPC after impacts. Never assign hate
// directly: a tank has to land an attack before the party can assist.
func (w *localWorld) decideParty(p *botParty, now time.Time) error {
	// The drop is not visible until this tick's lethal hit commits.
	if (w.squad != nil || w.solo) && len(w.writes.kills) > 0 {
		p.focus = nil
		return nil
	}
	if w.behavior != nil {
		if engaged, err := w.duels(p, now); engaged || err != nil {
			return err
		}
	}
	if w.squad != nil {
		if err := p.healSquad(now); err != nil {
			return err
		}
	}
	if w.solo && w.owned[0].health > 0 {
		if r := w.owned[0].actor.roster(); r != nil && r.members[0] != w.owned[0].actor {
			return w.assistLeader(p, w.owned[0], r, now)
		}
	}
	var tank, healer, leader *play
	var target *npc
	count, best := 0, 4
	dead, moving := false, false
	for _, b := range p.roster {
		s := p.members[b.ID]
		if s == nil || !s.inside || s.actor == nil {
			return nil
		}
		if s.health <= 0 {
			dead = true
			continue
		}
		if leader == nil {
			leader = s
		}
		if len(s.move.path) > 0 {
			moving = true
		}
		// The solo fighter owns its pulls. A missing tank only means a
		// casualty for the group policy, not for this one-member roster.
		if w.solo {
			tank = s
		}
		rank := 1
		switch b.Role {
		case "tank":
			tank = s
			rank = 2
		case "healer":
			healer = s
			rank = 0
		}
		for _, n := range w.sight.threats[s.actor] {
			if s.visible[n.id] != n {
				continue
			}
			count++
			if rank < best || rank == best && n.id < target.id {
				best, target = rank, n
			}
		}
	}
	if dead {
		p.focus = nil
		p.resting = true
		if leader != nil {
			p.anchor = int64(leader.actor.id)
		}
	}
	if count == 0 {
		if !dead && p.focus != nil && w.sight.settling[p.focus] {
			p.focus = nil
			return nil
		}
		if r, ok := w.aid[p]; ok {
			return p.protect(now, r)
		}
		if p.escape != nil {
			if moving {
				return nil
			}
			p.escape = nil
			if !dead && leader != nil {
				p.recoverUntil = now.Add(20 * time.Second)
				p.searchAfter = now.Add(time.Duration(leader.actor.id%8) * 100 * time.Millisecond)
				p.anchor = int64(leader.actor.id)
				for id := range p.members {
					p.assembling[id] = true
				}
			}
		}
		if dead && healer != nil {
			if moving, err := p.returnToFallen(now, healer, w.sight.targets[healer.cell]); moving || err != nil {
				return err
			}
		}
		if !dead && p.focus == nil && p.camp == nil {
			if busy, err := p.collect(now); busy || err != nil {
				return err
			}
		}
		if !dead && leader != nil && now.Before(p.recoverUntil) && p.focus == nil {
			return w.regroup(p, leader, now)
		}
		return p.choose(now, w.claims, w.sight.targets)
	}
	p.camp = nil
	p.recoverUntil = time.Time{}
	v := p.view(now)
	if len(v) == 0 {
		return nil
	}
	critical := false
	for _, b := range p.roster {
		f := v[b.ID]
		if f.HP > 0 && f.HP <= .30*f.MaxHP {
			critical = true
		}
	}
	// Local policy: break contact on loss of a member or when three
	// attackers coincide with critical HP. Keep the same rally point.
	if p.escape != nil || dead || tank == nil || count >= 3 && critical {
		return p.withdraw(now, leader, target, v, w.sight.targets[leader.cell], w.exits[p])
	}
	if best == 2 && count == 1 && !critical && p.focus == target {
		return p.chooseView(now, w.claims, w.sight.targets, v)
	}
	if healer != nil && !p.live {
		if err := p.triage(now, v, healer, tank, critical); err != nil {
			return err
		}
	}
	if other := w.claims[target]; other != nil && other != p {
		return nil
	}
	p.focus = target
	for _, b := range p.roster {
		s := p.members[b.ID]
		if err := s.emergencyPotion(now, v[b.ID].MaxHP); err != nil {
			return err
		}
		if s == healer {
			continue
		}
		attack := s == tank || best == 2
		if s.auto != nil && (!attack || s.auto != target) {
			if err := s.stopAttack(); err != nil {
				return err
			}
		}
		if !attack || v[b.ID].CombatBlocked || s.visible[target.id] != target || s.auto == target {
			continue
		}
		if err := s.engage(now, target, true); err != nil {
			return err
		}
	}
	return nil
}

// Only close the gap after disengaging. The normal revival decision
// still validates the target, skill, MP and line of sight before impact.
func (p *botParty) returnToFallen(now time.Time, h *play, nearby []huntTarget) (bool, error) {
	if len(h.pending) > 0 || now.Before(h.ready) {
		return false, nil
	}
	for _, b := range p.roster {
		s := p.members[b.ID]
		if s.health > 0 {
			continue
		}
		from, to := position(h.selected), position(s.selected)
		for _, d := range h.base().skills {
			reach, ok := supportRank(d)
			if !ok || d.ID != 1016 || h.mp < d.Cost || now.Before(h.skillReuse[d.ID]) || distance3(from, to) <= float64(reach) {
				continue
			}
			if len(h.move.path) > 0 {
				return true, nil
			}
			path := h.game.geo.destinations(from, to)
			if len(path) == 0 || distance3(path[len(path)-1], to) > float64(reach) {
				return false, nil
			}
			for _, end := range path {
				if p.routeRisk(from, end, nearby) > 0 {
					return false, nil
				}
				from = end
			}
			return true, h.partyMove(now, to)
		}
		break
	}
	return false, nil
}

func (p *botParty) triage(now time.Time, v pop.FightView, h, tank *play, critical bool) error {
	id := int64(h.actor.id)
	if len(h.pending) > 0 {
		if h.pending[0].support != nil && h.target != h.actor.id && supportDanger(h, v[id].MaxHP) {
			return h.action(packet{0x37}.short(0), now)
		}
		return nil
	}
	priority := int64(tank.actor.id)
	if critical {
		priority = 0 // Choose the lowest HP ratio regardless of role.
	}
	cast := p.roster.Heal(v, id, priority, now.UnixMilli())
	if cast.Skill == 0 {
		return nil
	}
	for _, a := range v[id].Skills {
		if a.ID == cast.Skill && !critical && (p.resting || v[id].MP-a.MP < .18*v[id].MaxMP) {
			return nil
		}
	}
	return p.support(now, cast, 0)
}

func (p *botParty) withdraw(now time.Time, leader *play, threat *npc, v pop.FightView, nearby []huntTarget, plan *exitPlan) error {
	p.focus = nil
	p.resting = true
	p.danger = threat.point
	origin := position(leader.selected)
	replan := p.escape == nil || distance3(origin, *p.escape) < 16
	if !replan && !now.Before(p.checkRoute) {
		p.checkRoute = now.Add(time.Second)
		replan = p.routeBlocked(nearby)
	}
	if replan {
		p.checkRoute = now.Add(time.Second)
		var dest point
		ok := plan != nil && plan.leader == leader && plan.threat == threat
		if ok {
			dest = plan.dest
		} else {
			dest, ok = p.safeExit(leader, threat, nearby)
		}
		if ok {
			p.escape = &dest
		}
		if p.escape == nil {
			return nil
		}
	}
	dest := *p.escape
	for j, b := range p.roster {
		s := p.members[b.ID]
		if s.health <= 0 {
			continue
		}
		if err := s.emergencyPotion(now, v[b.ID].MaxHP); err != nil {
			return err
		}
		if len(s.move.path) > 0 && s.closingOn == nil && (s.move.path[len(s.move.path)-1] == dest || len(s.move.remaining) > 0 && s.move.remaining[len(s.move.remaining)-1] == dest) {
			continue
		}
		// nextSegment checks both endpoints after normal terrain validation.
		if plan != nil && s.writes != nil && j < len(plan.paths) {
			s.writes.segment = plan.paths[j]
		}
		if err := s.partyMove(now, dest); err != nil {
			return err
		}
	}
	return nil
}
