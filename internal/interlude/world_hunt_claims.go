package interlude

import "time"

// Only the owning world loop accesses these intentions. They do not change
// NPC hate, rewards or the ability of a player to attack.
type huntClaims map[*npc]*huntingParty

func (p *huntingParty) huntingTarget() *npc {
	if p.trip != nil {
		return p.campMob
	}
	return p.focus
}

// Preserve ongoing approaches even when their party runs later in this tick.
// Rebuilding drops stale references after removal or regrouping.
func (w *worldTrio) beginHunts() {
	if w.claims == nil {
		w.claims = make(huntClaims, len(w.parties))
	}
	clear(w.claims)
	for _, p := range w.parties {
		if n := p.huntingTarget(); n != nil {
			w.claims[n] = p
		}
	}
}

func (w *worldTrio) hunt(p *huntingParty, now time.Time) error {
	old := p.huntingTarget()
	p.claims = w.claims
	err := p.pulse(now)
	p.claims = nil
	if old != nil && w.claims[old] == p {
		delete(w.claims, old)
	}
	if n := p.huntingTarget(); n != nil {
		w.claims[n] = p
	}
	return err
}
