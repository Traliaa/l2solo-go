package interlude

import (
	"os"
	"time"
)

// FarmArrival.matches checks the marker against the terrain, without
// changing the click, the field anchor or the character position. CT0
// uses <90 and a 64-unit height limit for fields, not HF's 340.
type bartzArrivalKind byte

const (
	farmArrival bartzArrivalKind = iota + 1
	followArrival
)

func (g *region) bartzGroundArrival(kind bartzArrivalKind, from, marker point) bool {
	if g == nil || kind != farmArrival && kind != followArrival {
		return false
	}
	within := func(d float64) bool {
		return kind == farmArrival && d < 90 || kind == followArrival && d <= 350
	}
	if !within(distance2(from, marker)) {
		return false
	}
	// No fallback layer for unloaded or ambiguous off-map coordinates.
	surface, ok := g.layerAt(marker, false)
	offset := absDelta(marker.z, surface.z)
	if !ok || surface.mask == 0 || offset < 1 || offset > 240 {
		return false
	}
	ground := point{marker.x, marker.y, surface.z}
	dz := absDelta(from.z, ground.z)
	if dz > 110 || kind == farmArrival && dz > 64 || !within(distance3(from, ground)) {
		return false
	}
	actor, ok := g.layerAt(from, false)
	return ok && actor.mask != 0 && absDelta(from.z, actor.z) <= 110 &&
		g.canMoveToTarget(from, ground, geoPolicy{}) && g.canMoveToTarget(ground, from, geoPolicy{})
}

// Both callers are final-destination checks. Never apply the correction
// inside walkCourseLeg, which also serves merchants, quests and gates.
func (p *huntingParty) bartzArrival(s *play, kind bartzArrivalKind, marker point, now time.Time) bool {
	if s.game.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_FARM_ARRIVAL") != "1" ||
		p.trip != nil || p.focus != nil || p.raid.travel != nil || p.raid.boss != nil || p.raid.plan != nil ||
		!s.partyReady(now) || len(s.move.path) != 0 || len(s.move.remaining) != 0 || s.closingOn != nil || s.auto != nil ||
		s.approaching != 0 || s.arrival != nil || s.controlled(now, true) {
		return false
	}
	r := s.actor.roster()
	if r == nil && len(p.members) != 1 || r != nil && (len(r.members) != len(p.members) || r.channelPool) {
		return false
	}
	owned := false
	for _, m := range p.members {
		if !m.worldBot || m.localMapBot || m.qaPilot || m.game != s.game || !m.ownsCharacter() || !m.actor.mapBot ||
			m.actor.roster() != r || r != nil && !r.contains(m.actor.id) || m.actor.match.Load() != nil ||
			m.store != nil || m.stall != nil || m.managing || m.bazaar.visit != nil || m.errand != nil || m.arrival != nil {
			return false
		}
		owned = owned || m == s
	}
	if !owned {
		return false
	}
	switch kind {
	case farmArrival:
		if p.campus == nil || !p.fieldFound || p.fieldLevel < 1 || marker != p.home {
			return false
		}
	case followArrival:
		if r == nil || len(r.members) < 2 || r.members[0] == s.actor || !s.game.bartzOrdersEnabled() {
			return false
		}
		o := r.campOrder.Load()
		if o == nil || o.stay || o.assist != nil || !now.Before(o.until) {
			return false
		}
		for _, leader := range p.members {
			if leader.actor == r.members[0] {
				return marker == position(leader.selected) && len(leader.move.path) == 0 && len(leader.move.remaining) == 0 &&
					s.game.geo.bartzGroundArrival(kind, position(s.selected), marker)
			}
		}
		return false
	}
	return s.game.geo.bartzGroundArrival(kind, position(s.selected), marker)
}
