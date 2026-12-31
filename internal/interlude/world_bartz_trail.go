package interlude

// Trail.result looks farther than CT0 postFilter, which can retain an
// early corner when the next point is blocked but a farther one is clear.
// The caller has already checked the complete original raid route.
func (g *Game) bartzTrail(from point, path []point) []point {
	if len(path) < 2 {
		return path
	}
	out := make([]point, 0, len(path))
	for i := 0; i < len(path); {
		j := min(i+13, len(path)-1)
		for j > i && !g.raidShortcut(from, path[j]) {
			j--
		}
		from = path[j]
		out = append(out, from)
		i = j + 1
	}
	return out
}

func (g *Game) raidShortcut(from, to point) bool {
	d := distance2(from, to)
	policy := geoPolicy{avoidObstructed: true, pathfinding: true}
	if d < 1 || d > 1450 || float64(absDelta(from.z, to.z)) > 100+1.35*d || !g.geo.canMoveToTarget(from, to, policy) {
		return false
	}
	// Recheck the individual 320-unit clicks. Rounding the full line
	// once does not necessarily visit the same cells as advance().
	for _, step := range g.raidSteps(from, []point{to}) {
		if !g.geo.canMoveToTarget(from, step, policy) {
			return false
		}
		line := g.geo.segment(from, step)
		if len(line) == 0 || !g.geo.huntSegmentOK(line) {
			return false
		}
		for _, p := range line {
			if g.bartzDamageAt(p) {
				return false
			}
		}
		from = step
	}
	return from == to
}
