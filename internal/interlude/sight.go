// Living Worlds CT0 GeoEngine.canSeeTarget and GridLineIterator3D.
package interlude

import "math"

func (r *region) sightHeight(prev, next point) (int32, bool) {
	at := point{next.x*16 + 8, next.y*16 + 8, prev.z}
	v, ok := r.nearest(at)
	if !ok {
		return 0, false
	}
	if r.cross(prev.x, prev.y, prev.z, next.x, next.y) {
		return v.z, true
	}
	kind, data, n := r.block(at)
	if kind != 2 {
		return max(prev.z, v.z), true
	}
	higher := int32(math.MaxInt32)
	for i := range n {
		z := int32(int16(le.Uint16(data[i*2:])&0xfff0)) >> 1
		if z >= prev.z {
			higher = min(higher, z)
		}
	}
	if higher == math.MaxInt32 {
		return prev.z, true
	}
	return higher, true
}

// Trace from the higher end. Only a change of horizontal cell counts as a step.
func (r *region) canSeeTarget(from, to point) bool {
	a, ok := r.nearest(from)
	if !ok {
		return false
	}
	b, ok := r.nearest(to)
	if !ok {
		return false
	}
	start, end := point{from.x >> 4, from.y >> 4, a.z}, point{to.x >> 4, to.y >> 4, b.z}
	if start.x == end.x && start.y == end.y {
		return a.z == b.z
	}
	if start.z < end.z {
		start, end = end, start
	}
	steps := max(absDelta(start.x, end.x), absDelta(start.y, end.y), absDelta(start.z, end.z))
	prev := start
	index := 0
	for i := int64(1); i <= steps; i++ {
		// Dominant-axis Bresenham with the initial half-step error.
		axis := func(a, b int32) int32 {
			delta := int32((i*absDelta(a, b) + steps/2) / steps)
			if a > b {
				return a - delta
			}
			return a + delta
		}
		cur := point{axis(start.x, end.x), axis(start.y, end.y), axis(start.z, end.z)}
		if cur.x == prev.x && cur.y == prev.y {
			continue
		}
		ceiling := cur.z + 48
		if index < 2 {
			ceiling = start.z + 48
		}
		z, valid := r.sightHeight(prev, cur)
		if !valid || z > ceiling {
			return false
		}
		if cur.x != prev.x && cur.y != prev.y {
			for _, side := range []point{{prev.x, cur.y, cur.z}, {cur.x, prev.y, cur.z}} {
				h, valid := r.sightHeight(prev, side)
				ground, loaded := r.nearest(point{side.x*16 + 8, side.y*16 + 8, side.z})
				if !valid || !loaded || h > ceiling || h > ground.z {
					return false
				}
			}
		}
		prev = cur
		prev.z = z
		index++
	}
	return true
}
