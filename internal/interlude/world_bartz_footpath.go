package interlude

import "math"

// Convert before subtracting: a rejected destination must not wrap into
// the local boarding or walking radius at opposite int32 coordinates.
func raidDistance(a, b point) float64 {
	return math.Hypot(distance2(a, b), float64(a.z)-float64(b.z))
}

// Footpath.score, evaluated per actual NORMAL link rather than the
// nearest stop in a global network. Only a preflighted offer can win.
// The score is a tie-breaker in distance units, never an Adena charge.
func footpathScore(landing, target point, direct float64) float64 {
	if direct < 2600 {
		return 0
	}
	dx := float64(landing.x) - float64(target.x)
	dy := float64(landing.y) - float64(target.y)
	dz := float64(landing.z) - float64(target.z)
	weighted := math.Sqrt(dx*dx + dy*dy + 6*dz*dz)
	return 2.8 * max(0, min(direct, weighted, 50000)-1500)
}
