package interlude

// The client gets one straight MoveToLocation per leg. Keep its vertical
// span below ValidatePosition's 64-unit tolerance even across a landing.
// Validate the actual rounded cell crossings, including segment's final
// point, which may have been replaced with a different destination layer.
func (r *region) clickLeg(path []point) []point {
	if len(path) < 2 {
		return nil
	}
	prev := path[0]
	low, high := prev.z, prev.z
	for i := 1; i < len(path); i++ {
		p := path[i]
		x, y := p.x>>4, p.y>>4
		if x == prev.x>>4 && y == prev.y>>4 && p.z == prev.z {
			continue
		}
		v, ok := r.layerAt(point{p.x, p.y, prev.z}, false)
		if !ok || v.mask == 0 || v.z != p.z || p.z-prev.z > maxStep || !r.cross(prev.x>>4, prev.y>>4, prev.z, x, y) {
			return nil
		}
		if prev.z-p.z > maxStep {
			// Preserve downhill drops on single surfaces, never change floors.
			_, _, a := r.block(prev)
			_, _, b := r.block(p)
			if a != 1 || b != 1 {
				return nil
			}
			if i > 1 {
				return path[:i]
			}
			return path[:2]
		}
		low, high = min(low, p.z), max(high, p.z)
		if high-low > 48 {
			// End before the next step. Retain the original waypoint on the route.
			return path[:i]
		}
		prev = p
	}
	return path
}

func (r *region) sameClickFloor(from, reported point) bool {
	at, ok := r.layerAt(point{reported.x, reported.y, from.z}, false)
	if !ok || at.mask == 0 {
		return false
	}
	client, ok := r.layerAt(reported, false)
	return ok && client.z == at.z && absDelta(at.z, from.z) <= 64
}
