package interlude

import "time"

// East hunting grounds to Prefect Karukia (CT0 0.1.27). The direct
// course repeatedly stops at terrain west of the hunting grounds. These
// are ordinary walkable road and doorway cells derived from the loaded
// geodata, not teleport destinations. Every proposed leg is revalidated.
var orcRaiderApproach = [...]point{
	{-19272, -115864, -2576}, {-19576, -117368, -2496}, {-20600, -118392, -2280},
	{-21368, -119672, -2632}, {-22392, -120696, -2800}, {-23416, -121720, -2856},
	{-24440, -122744, -2832}, {-25464, -123768, -2640}, {-27000, -124024, -2344},
	{-28792, -124024, -2208}, {-30584, -124024, -2104}, {-32120, -124536, -1760},
	{-33912, -124536, -1712}, {-35448, -124536, -1488}, {-36984, -124536, -1056},
	{-38520, -124536, -704}, {-39800, -123512, -528}, {-41080, -122488, -344},
	{-42104, -121720, -232}, {-43128, -120696, -240}, {-44152, -119672, -240},
	{-45176, -118648, -240}, {-45944, -117112, -240}, {-45688, -115576, -240},
	{-45176, -114808, -240}, {-44920, -114296, -240}, {-45176, -114040, -232},
	{-45688, -114040, -240}, {-45736, -113736, -240}, {-45896, -113672, -200},
	{-46088, -113672, -200}, {-46312, -114088, -192}, {-46280, -114280, -200},
	{-46096, -114352, -200},
}

var orcRaiderMentorLocation = point{-45952, -114496, -200}

// Choose the furthest reachable forward point, never backtrack to an
// earlier part of a route once a member joined it. A member starting
// elsewhere can still take its ordinary path or an advertised gate.
func (r *region) orcRaiderTurn(from point, cursor int) (point, int, bool) {
	if r == nil || cursor < 0 || cursor >= len(orcRaiderApproach) {
		return point{}, cursor, false
	}
	for i := len(orcRaiderApproach) - 1; i >= cursor; i-- {
		at := orcRaiderApproach[i]
		d := distance3(from, at)
		if d < 16 || d > 1850 {
			continue
		}
		layer, ok := r.nearest(at)
		if !ok || layer.mask == 0 || layer.z != at.z || !r.canMoveToTarget(from, at, geoPolicy{}) {
			continue
		}
		if path := r.segment(from, at); len(path) != 0 && r.huntSegmentOK(path) {
			return at, i, true
		}
	}
	return point{}, cursor, false
}

func (trip *courseTrip) orcProfessionWaypoint(dest point, now time.Time) (point, bool) {
	s := trip.actor
	if !trip.profession || trip.back || s == nil || s.selected == nil || s.selected.ClassID != 44 ||
		trip.target == nil || trip.target.data == nil || trip.target.data.ID != 30570 ||
		trip.target.location() != orcRaiderMentorLocation || dest != orcRaiderMentorLocation {
		return point{}, false
	}
	at, next, ok := s.game.geo.orcRaiderTurn(position(s.selected), trip.orcRouteNext)
	if !ok {
		return point{}, false
	}
	trip.orcRouteNext = next
	// A real travel leg may exceed eight minutes at low running speed.
	// Extend once on joining this longer road; the ordinary stationary
	// watchdog still terminates blocked trips and never grants quest credit.
	if !trip.orcRouteJoined {
		trip.orcRouteJoined = true
		if end := now.Add(12 * time.Minute); trip.until.Before(end) {
			trip.until = end
		}
	}
	return at, true
}
