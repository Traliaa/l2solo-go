//go:build localdev && botworldtest

package interlude

import "time"

// Reserve an unengaged spawn during approach. Actual combat takes priority.
func (w *localWorld) reserveCamps(now time.Time) {
	for i := range w.parties {
		p := &w.parties[i]
		n := p.camp
		if n == nil {
			continue
		}
		st, alive := w.sight.states[n]
		if !alive || !now.Before(p.recoverUntil) || st.enemy != nil || w.claims[n] != nil || p.focus != nil {
			p.camp = nil
			continue
		}
		w.claims[n] = p
	}
}

// Use the normal support, recovery and formation decisions with no available
// targets until everyone is ready. Stagger only the search, never a heal.
func (w *localWorld) regroup(p *botParty, leader *play, now time.Time) error {
	empty := huntCells{}
	at := position(leader.selected)
	v := p.view(now)
	if len(v) == 0 {
		return nil
	}
	if !p.ready(v, at) || now.Before(p.searchAfter) {
		return p.choose(now, w.claims, empty)
	}
	for _, b := range p.roster {
		if v[b.ID].CombatBlocked {
			return p.choose(now, w.claims, empty)
		}
	}
	if p.camp == nil {
		p.camp = w.nextCamp(p, leader)
		if p.camp == nil {
			p.searchAfter = now.Add(time.Second)
		}
	}
	n := p.camp
	if n == nil {
		return p.choose(now, w.claims, empty)
	}
	st := w.sight.states[n]
	for _, s := range p.members {
		if s.visible[n.id] != n {
			p.camp = nil
			return p.choose(now, w.claims, empty)
		}
	}
	// Let choose use our reservation without advertising it as a busy target.
	delete(w.claims, n)
	err := p.choose(now, w.claims, huntCells{leader.cell: {st}})
	w.claims[n] = p
	if p.focus == n {
		p.camp = nil
		p.recoverUntil = time.Time{}
	}
	return err
}

func (w *localWorld) nextCamp(p *botParty, leader *play) *npc {
	at := position(leader.selected)
	targets := w.sight.targets[leader.cell]
	var best *npc
	var nearest float64
	for _, t := range targets {
		if t.enemy != nil || w.claims[t.n] != nil || distance3(t.at, p.danger) < 450 {
			continue
		}
		d := distance3(at, t.at)
		if best != nil && (d > nearest || d == nearest && t.n.id >= best.id) {
			continue
		}
		if !p.safeApproach(t, targets) {
			continue
		}
		best, nearest = t.n, d
	}
	return best
}

func (p *botParty) safeApproach(t huntTarget, nearby []huntTarget) bool {
	var last point
	checked := false
	for _, b := range p.roster {
		s := p.members[b.ID]
		if s.visible[t.n.id] != t.n {
			return false
		}
		from := position(s.selected)
		if checked && last == from {
			continue
		}
		checked, last = true, from
		if distance3(from, t.at) < 1 {
			continue
		}
		path := s.game.geo.destinations(from, t.at)
		if len(path) == 0 || distance3(path[len(path)-1], t.at) > 32 {
			return false
		}
		for _, to := range path {
			if p.routeRiskExcept(from, to, nearby, t.n) > 0 {
				return false
			}
			from = to
		}
	}
	return true
}
