package interlude

import (
	"math"
	"os"
	"time"
)

// Bartz-1000 PartySpacing.move(idle=true). Keep the slot once reached;
// only the reservation while en route expires after four normal HF ticks.
type bartzSpot struct {
	at, anchor, home point
	until            time.Time
}

func (p *huntingParty) atSpacingSpot(i int) bool {
	if i == 0 || i >= len(p.formation.spots) {
		return false
	}
	spot := p.formation.spots[i]
	return !spot.until.IsZero() && spot.home == p.home && distance3(position(p.members[0].selected), spot.anchor) < 49 &&
		distance3(position(p.members[i].selected), spot.at) < 24
}

func (p *huntingParty) bartzSpacing(now time.Time, hold float64) bool {
	if len(p.members) < 2 || len(p.members) > len(p.formation.spots) || p.focus != nil || p.trip != nil || p.resting || p.waitingParty ||
		hold > 0 || !p.formation.pullSince.IsZero() || now.Before(p.regroupUntil) || os.Getenv("L2SOLO_BARTZ_SPACING") != "1" {
		return false
	}
	lead := p.members[0]
	return lead.actor.roster() != nil && lead.partyReady(now) && lead.auto == nil && lead.closingOn == nil &&
		len(lead.move.path) == 0 && len(lead.move.remaining) == 0 && distance3(position(lead.selected), p.home) < 160
}

func bartzSpacingRadius(s *play) float64 {
	switch fieldRole(s) {
	case 0:
		return 118
	case 2:
		return 185
	}
	switch starterFor(s.selected.ClassID) {
	case 10, 25, 38, 49:
		return 170
	}
	if s.bag().hasBow() {
		return 170
	}
	return 109
}

func (p *huntingParty) spacingFree(i int, at point, now time.Time) bool {
	for j, mate := range p.members {
		if j == i || mate.health <= 0 {
			continue
		}
		spot := p.formation.spots[j]
		if distance3(position(mate.selected), at) < 57 || !now.After(spot.until) && distance2(spot.at, at) < 60 {
			return false
		}
	}
	return true
}

func spacingMod(x, m int32) float64 { return float64((x%m + m) % m) }

func (p *huntingParty) spacingGoal(i int, now time.Time) (point, bool) {
	lead, s := p.members[0], p.members[i]
	from, anchor := position(s.selected), position(lead.selected)
	id := s.selected.ObjectID
	angle := (spacingMod(lead.selected.ObjectID, 360) + float64(i)*137.51 + spacingMod(id*31, 21)) * math.Pi / 180
	radius := bartzSpacingRadius(s) * (.72 + spacingMod(id*137, 29)/100)
	geo := s.game.geo
	if geo == nil {
		return point{}, false
	}
	for k := range 10 {
		if k == 6 {
			radius *= .64
		}
		sin, cos := math.Sincos(angle + float64(k)*2.4)
		at := point{anchor.x + int32(cos*radius), anchor.y + int32(sin*radius), anchor.z}
		layer, ok := geo.entrySurface(at)
		if !ok || absDelta(layer.z, anchor.z) > 70 {
			continue
		}
		at.z = layer.z
		if p.spacingFree(i, at, now) && geo.canMoveToTarget(from, at, geoPolicy{}) &&
			geo.canMoveToTarget(anchor, at, geoPolicy{}) && geo.canMoveToTarget(at, anchor, geoPolicy{}) {
			return at, true
		}
	}
	return point{}, false
}

func (p *huntingParty) spaceAtCamp(i int, now time.Time) (bool, error) {
	lead, s := p.members[0], p.members[i]
	anchor, from := position(lead.selected), position(s.selected)
	field, _ := s.fieldRole()
	if !s.worldBot || !s.partyReady(now) || s.actor.roster() != lead.actor.roster() || s.controlled(now, true) ||
		s.actor.match.Load() != nil || s.inSiege(field) || s.store != nil || s.stall != nil || s.bazaar.visit != nil ||
		s.fishingSession != nil || s.auto != nil || s.closingOn != nil || len(s.move.path) > 0 || len(s.move.remaining) > 0 ||
		distance3(from, anchor) > 240 || len(lead.move.path) > 0 || len(lead.move.remaining) > 0 {
		return false, nil
	}
	overlap := false
	for _, earlier := range p.members[:i] {
		if earlier.health > 0 && distance3(from, position(earlier.selected)) < 49 {
			overlap = true
			break
		}
	}
	if !overlap {
		// Avoid a loop between the normal arrival slot and the new resting spot.
		return p.atSpacingSpot(i), nil
	}
	for _, n := range s.visible {
		if n == nil {
			continue
		}
		n.mu.Lock()
		threat := n.hp > 0 && n.hate[s.actor] > 0
		n.mu.Unlock()
		if threat {
			return false, nil
		}
	}
	at, ok := p.spacingGoal(i, now)
	if !ok {
		return false, nil
	}
	if err := s.processAt(s.ctx, packet{1}.ints(at.x, at.y, at.z, from.x, from.y, from.z, 1), now); err != nil {
		return false, err
	}
	if len(s.move.path) == 0 {
		return false, nil
	}
	p.formation.spots[i] = bartzSpot{at: at, home: p.home, anchor: anchor, until: now.Add(8 * time.Second)}
	return true, nil
}
