package interlude

import "time"

// PartyCamp.anchor chooses a bot at the front rather than the human
// issuing the order. The position is fixed even if the front later moves.
// Caller holds Game.mu. Only published peer snapshots are read here.
func bartzCampAnchor(r *partyRoster) (point, bool) {
	var anchor point
	best := 0
	for _, a := range r.members {
		if !a.worldHunter || a.roster() != r || a.match.Load() != nil {
			continue
		}
		v := a.view.Load()
		if v == nil || v.dead {
			continue
		}
		rank := 2
		switch classFamily(v.class) {
		case 4, 5, 6, 20, 33:
			rank = 3
		case 15, 16, 17, 21, 29, 30, 34, 42, 43, 50, 51, 52:
			rank = 1
		}
		if rank > best {
			best, anchor = rank, v.point
		}
	}
	return anchor, best > 0
}

func (p *huntingParty) bartzStay() *bartzCampOrder {
	r := p.members[0].actor.roster()
	if r == nil || len(r.members) < 2 || p.trip != nil {
		return nil
	}
	o := r.campOrder.Load()
	if o == nil || !o.stay || !p.members[0].game.bartzOrdersEnabled() {
		return nil
	}
	leader := r.members[0]
	if v := leader.view.Load(); v == nil || v.dead || leader.roster() != r || leader.match.Load() != nil {
		return nil
	}
	for _, s := range p.members {
		if !s.worldBot || s.qaPilot || s.actor.roster() != r || s.errand != nil {
			return nil
		}
	}
	return o
}

// PartyCamp.step: stay near the front, and bring it back towards the
// anchor beyond 650 units. Never use a gate or make the player move.
func (p *huntingParty) holdBartzCamp(o *bartzCampOrder, now time.Time) error {
	front := position(p.members[0].selected)
	for i, s := range p.members {
		if !s.partyReady(now) || s.auto != nil || s.closingOn != nil || s.controlled(now, false) || p.bartzStay() != o {
			continue
		}
		from := position(s.selected)
		dest, radius := o.anchor, 650.
		if i != 0 && distance3(front, o.anchor) <= 650 {
			dest, radius = front, 365
		}
		if len(s.move.path) > 0 || len(s.move.remaining) > 0 {
			// Stop a pre-order field march, but let a return leg finish.
			path := s.move.remaining
			if len(path) == 0 {
				path = s.move.path
			}
			if distance3(path[len(path)-1], dest) <= radius {
				continue
			}
			if err := s.send(s.stopMoving()); err != nil {
				return err
			}
			s.huntWalk = huntWalk{}
		}
		if distance3(from, dest) > radius {
			if err := s.walkCourseLeg(dest, now); err != nil {
				return err
			}
		}
	}
	return nil
}
