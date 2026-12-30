package interlude

// CT0 0.1.27. The western slope initially runs away from Jasmine.
// Only the southern entrance reaches her layer below the village.
var qaJasminePass = [...]point{
	{-5704, 14318, -1976}, {-7064, 14088, -2752}, {-7320, 14200, -2816},
	{-7576, 14456, -2856}, {-7576, 14968, -2656}, {-6728, 15832, -2064},
	{-5736, 16696, -1808}, {-5016, 17416, -1624}, {-4744, 17544, -1472},
	{-3016, 17672, -1944}, {-1224, 17672, -2960}, {568, 17672, -3304},
	{1400, 18536, -3136}, {1560, 19384, -3104}, {2040, 20264, -3320},
	{2136, 20392, -3424}, {3048, 20376, -3664}, {3352, 20216, -3664},
	{3640, 19912, -3496}, {3784, 19912, -3496}, {3832, 19816, -3416},
	{5592, 19720, -3720}, {6520, 19576, -3688}, {6744, 19464, -3720},
	{6760, 19096, -3816}, {6568, 18600, -3984}, {6392, 18584, -4016},
	{6296, 18552, -4056}, {6184, 18456, -4112}, {6168, 18280, -4176},
	{6168, 18104, -4232}, {6776, 17704, -4360}, {7672, 17544, -4376},
	{9000, 17048, -4584}, {9864, 16664, -4568}, {9928, 16424, -4568},
	{9720, 15576, -4568},
}

// Start near the normal randomised Gludio landing. The last points
// are inside the two buildings, in sight of the respective trainer.
var qaSoriusDoor = [...]point{
	{-12694, 122776, -3112}, {-13320, 122616, -3048}, {-13320, 122440, -2984},
	{-14040, 122440, -3096}, {-14024, 122568, -3112}, {-13768, 122776, -3112}, {-13592, 122776, -3104},
}
var qaVirgilDoor = [...]point{
	{-12694, 122776, -3112}, {-12392, 122968, -3104}, {-12392, 123336, -3104},
	{-12408, 123352, -3104}, {-12696, 123336, -3104}, {-12696, 123256, -3096},
}

// Rejoin the nearest part after admission. Check both the cell trace
// and actual rounded movement before proposing a single ordinary click.
func (r *region) qaRouteTurn(from point, route []point) (point, bool) {
	nearest, best := -1, 1050.0
	for i, at := range route {
		if d := distance3(from, at); d < best {
			nearest, best = i, d
		}
	}
	if nearest < 0 {
		return point{}, false
	}
	for i := min(nearest+1, len(route)-1); i >= nearest; i-- {
		at := route[i]
		d := distance2(from, at)
		if d < 1 || d > 2100 {
			continue
		}
		layer, ok := r.entrySurface(at)
		if !ok || layer.z != at.z || !r.canMoveToTarget(from, at, geoPolicy{}) {
			continue
		}
		if path := r.segment(from, at); len(path) > 0 && r.huntSegmentOK(path) {
			return at, true
		}
	}
	return point{}, false
}

func (s *play) qaGludioDoor(n *npc) (point, bool) {
	from := position(s.selected)
	switch {
	case s.selected.ClassID == 18 && s.journal[406] == 0 && n.data.ID == 30327 && n.location() == (point{-13440, 122643, -3103}):
		return s.game.geo.qaRouteTurn(from, qaSoriusDoor[:])
	case s.selected.ClassID == 31 && s.journal[410] == 0 && n.data.ID == 30329 && n.location() == (point{-12791, 123259, -3102}):
		return s.game.geo.qaRouteTurn(from, qaVirgilDoor[:])
	}
	return point{}, false
}
