package interlude

import (
	"math"
	"time"
)

// Use ordinary movement modes. A front runner slows down before the
// formation has to stop. A trailing walker can catch up at normal run speed.
func (p *huntingParty) matchPace(now time.Time) error {
	near, far := math.Inf(1), 0.
	for _, s := range p.members {
		d := distance3(position(s.selected), p.home)
		near, far = min(near, d), max(far, d)
	}
	for _, s := range p.members {
		if !s.worldBot || !s.inside || s.health <= 0 || s.controlled(now, true) {
			continue
		}
		d := distance3(position(s.selected), p.home)
		walk := s.walking
		switch {
		case p.focus != nil || len(p.members) < 2 || p.trip != nil || s.closingOn != nil || !s.partyIdle():
			if s.paceWalk {
				walk = false
			}
		case d-near > 64 || now.Before(p.regroupUntil):
			walk = false
		case far > 200 && far-d > 90:
			walk = true
		case s.paceWalk && (far-d < 40 || far <= 200):
			walk = false
		}
		if walk != s.walking {
			mode := int32(1)
			if walk {
				mode = 0
			}
			if err := s.send(s.changeSpeed(packet{0x1c}.ints(mode), now)); err != nil {
				return err
			}
			s.paceWalk = walk
		}
	}
	return nil
}

func (p *huntingParty) clearApproach(at point) bool {
	for _, s := range p.members {
		from := position(s.selected)
		if !s.game.geo.huntSight(from, at) || !s.game.geo.canMoveToTarget(from, at, geoPolicy{}) {
			return false
		}
	}
	return true
}

// Orient the approach relative to the field, not the map axes.
// Keep the original destination at a cliff or a blocked doorway.
func (p *huntingParty) fieldSlot(i int, dest point) point {
	if len(p.members) < 2 {
		return dest
	}
	// Share the passage through a bottleneck before fanning out.
	from := position(p.members[i].selected)
	geo := p.members[i].game.geo
	if geo == nil || !geo.canMoveToTarget(from, dest, geoPolicy{}) {
		return dest
	}
	lead := p.origin
	if lead == (point{}) || lead == dest {
		lead = position(p.members[0].selected)
	}
	d := distance2(lead, dest)
	if d < 1 {
		return dest
	}
	dx, dy := float64(dest.x-lead.x)/d, float64(dest.y-lead.y)/d
	role := fieldRole(p.members[i])
	ahead, side := 0., 0.
	switch role {
	case 0:
		ahead = 48
	case 1:
		side = 48
	case 2:
		ahead = -64
	}
	for _, mate := range p.members[:i] {
		if fieldRole(mate) == role {
			side -= 40
		}
	}
	at := dest
	at.x += int32(math.Round(dx*ahead - dy*side))
	at.y += int32(math.Round(dy*ahead + dx*side))
	layer, ok := geo.entrySurface(at)
	if !ok || absDelta(layer.z, dest.z) > maxStep {
		return dest
	}
	at.z = layer.z
	if !geo.canMoveToTarget(from, at, geoPolicy{}) || !geo.canMoveToTarget(dest, at, geoPolicy{}) || !geo.canMoveToTarget(at, dest, geoPolicy{}) {
		return dest
	}
	return at
}
