package interlude

// A staircase may return to the same horizontal cell at another height.
// Use exact layers only for bot detours, leaving normal CT0 searches alone.
func (r *region) huntTurns(from, to point) []point {
	start, ok := r.nearest(from)
	if !ok {
		return nil
	}
	end, ok := r.nearest(to)
	if !ok || end.mask == 0 {
		return nil
	}
	a, b := point{from.x >> 4, from.y >> 4, start.z}, point{to.x >> 4, to.y >> 4, end.z}
	s := search{r: r, target: b, baseX: a.x + (b.x-a.x-256)/2, baseY: a.y + (b.y-a.y-256)/2, size: 256, floors: make(map[point]*node)}
	goal := s.route(a, b)
	if goal == nil {
		return nil
	}
	return turns(goal)
}

// Use the same rounded points as advance, not just the line between cell centres.
func (r *region) huntSegmentOK(path []point) bool {
	prev := path[0]
	for _, pt := range path[1:] {
		x, y := pt.x>>4, pt.y>>4
		if x == prev.x>>4 && y == prev.y>>4 && pt.z == prev.z {
			continue
		}
		v, ok := r.nearest(point{pt.x, pt.y, prev.z})
		if !ok || v.mask == 0 || v.z-prev.z > maxStep || absDelta(v.z, pt.z) > maxStep || !r.cross(prev.x>>4, prev.y>>4, prev.z, x, y) {
			return false
		}
		prev = pt
	}
	return true
}

func (r *region) huntPath(from, to point) []point {
	path := r.postFilter(from, r.huntTurns(from, to), true)
	prev := from
	for _, p := range path {
		if !r.canMoveToTarget(prev, p, geoPolicy{}) {
			return nil
		}
		prev = p
	}
	return path
}

func (r *region) validHuntRoute(from, to point, path []point, limit float64) bool {
	if len(path) == 0 {
		return false
	}
	last := path[len(path)-1]
	if distance2(last, to) > limit || !r.huntSight(last, to) {
		return false
	}
	if absDelta(from.z, to.z) > 64 {
		for _, step := range path {
			if !r.canMoveToTarget(from, step, geoPolicy{}) {
				return false
			}
			from = step
		}
	}
	return true
}

func (r *region) huntSight(from, to point) bool {
	if absDelta(from.z, to.z) > 64 {
		at, ok := r.nearest(point{to.x, to.y, from.z})
		dest, loaded := r.nearest(to)
		if !ok || !loaded || at.z != dest.z {
			return false
		}
	}
	return r.canSeeTarget(from, to)
}
