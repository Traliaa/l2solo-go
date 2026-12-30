package interlude

import (
	"os"
	"time"
)

// Bartz-1000 HuntRange.radius. Count completed empty field surveys, never
// raw simulation ticks, so the search does not expand during cooldowns.
func bartzRadius(solo bool, misses int) float64 {
	if solo {
		return [...]float64{1550, 1950, 2350}[min(misses, 2)]
	}
	return [...]float64{1100, 1450, 1750}[min(misses, 2)]
}

// HuntBand.accepts: every member must be within three levels of the mob.
func bartzBand(lowest, highest, level int32) bool {
	return level >= max(1, highest-3) && level <= lowest+3
}

// Only supplement a failed local search. Keep the existing field, threat
// response, quest logic, and movement validation in charge of the hunt.
func (p *huntingParty) bartzPull(now time.Time) *npc {
	previous := p.response.pullRadius
	p.response.pullRadius = 0
	if p.campus == nil || !p.fieldFound || os.Getenv("L2SOLO_BARTZ_HUNT") != "1" {
		return nil
	}
	lead := p.members[0]
	from := position(lead.selected)
	if distance3(from, p.home) > 900 {
		return nil
	}
	low := lead.base().level
	high := low
	for _, s := range p.members {
		if s.game.geo == nil || len(s.move.path) != 0 || len(s.move.remaining) != 0 {
			return nil
		}
		level := s.base().level
		low, high = min(low, level), max(high, level)
	}
	radius := bartzRadius(len(p.members) == 1, p.survey.empty)
	if !p.formation.pullSince.IsZero() {
		// Waiting for formation clears the survey, but is still the same pull.
		radius = max(radius, previous)
	}
	var best *npc
	bestDist := radius
search:
	for _, n := range lead.visible {
		if n.data == nil || !huntSpawn(n) || !bartzBand(low, high, n.data.Level) || p.claims[n] != nil && p.claims[n] != p {
			continue
		}
		at := n.location()
		d := distance3(from, at)
		if d > bestDist || d == bestDist && best != nil && n.id >= best.id {
			continue
		}
		if p.response.avoid(n, now) || p.priorityWithin(n, now, radius) != 1 {
			continue
		}
		for _, mate := range p.members[1:] {
			if mate.visible[n.id] != n {
				continue search
			}
		}
		if !p.clearApproach(at) {
			continue
		}
		best, bestDist = n, d
	}
	if best != nil {
		p.response.pullRadius = radius
	}
	return best
}
