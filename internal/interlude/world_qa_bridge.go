package interlude

// The village sits above another walkable layer. The nearest point in
// XY can be directly under Mirabel. Follow the southeast bridge using
// normal clicks, checking each leg against the installed terrain.
var qaMirabelBridge = [...]point{
	{47768, 52520, -3824}, {48648, 53512, -3648}, {48712, 54024, -3368},
	{49032, 53960, -3240}, {49256, 53608, -3216}, {49160, 53512, -3192},
	{48360, 52680, -3032}, {47560, 51848, -2992}, {47182, 51575, -2992},
}

func (s *play) qaGateApproach(from point, gate *npc) point {
	return s.courseGateApproach(from, gate, false)
}

func (s *play) courseGateApproach(from point, gate *npc, profession bool) point {
	to := gate.location()
	if (!s.qaPilot && !profession) || gate.data.ID != 30146 || to != (point{46926, 51511, -2976}) || from.z >= -3100 && distance2(from, to) < 400 {
		return to
	}
	// Rejoin near the current layer after a restart. Never walk back
	// toward the lower entrance merely because it is closer in XY.
	nearest, dist := -1, 1650.0
	for i, at := range qaMirabelBridge {
		if d := distance3(from, at); absDelta(from.z, at.z) <= 250 && d < dist {
			nearest, dist = i, d
		}
	}
	if nearest < 0 {
		return to
	}
	geo := s.game.geo
	for i := min(nearest+1, len(qaMirabelBridge)-1); i >= nearest; i-- {
		at := qaMirabelBridge[i]
		if distance2(from, at) < 16 || distance2(from, at) > 2100 {
			continue
		}
		layer, ok := geo.entrySurface(at)
		if !ok || layer.z != at.z || !geo.canMoveToTarget(from, at, geoPolicy{}) {
			continue
		}
		if path := geo.segment(from, at); len(path) > 0 && geo.huntSegmentOK(path) {
			return at
		}
	}
	return to
}

// Only spend a gate attempt after reaching a visible talk position.
// A blocked NPC cell need not block the adjacent interaction area.
func (s *play) qaGateWaypoint(from point, gate *npc) (point, bool) {
	return s.courseGateWaypoint(from, gate, false)
}

func (s *play) courseGateWaypoint(from point, gate *npc, profession bool) (point, bool) {
	to := gate.location()
	if !s.qaPilot && !profession {
		return to, false
	}
	d := distance3(from, to)
	if d <= 220 && s.game.geo.canSeeTarget(from, to) {
		return to, false
	}
	if gate.data.ID == 30134 && to == (point{9670, 15537, -4568}) && s.selected.ClassID == 31 && s.journal[410] == 0 {
		if via, ok := s.game.geo.qaRouteTurn(from, qaJasminePass[:]); ok {
			return via, true
		}
	}
	if via := s.courseGateApproach(from, gate, profession); via != to {
		return via, true
	}
	if d <= 900 {
		if via, ok := s.game.geo.qaTalkPoint(from, to); ok {
			return via, true
		}
	}
	return to, false
}

// A merchant whose only terrain is a roof far above its XML position
// can attract a shopping trip on every XP gain. Keep the NPC in byID
// for quests. Only exclude it from optional QA errands.
func qaMerchantFloor(geo *region, at point) bool {
	if geo == nil {
		return true
	}
	layer, ok := geo.nearest(at)
	if !ok {
		return false
	}
	if absDelta(layer.z, at.z) <= 220 {
		return true
	}
	for dx := int32(-14); dx <= 14; dx++ {
		for dy := int32(-14); dy <= 14; dy++ {
			p := point{(at.x>>4+dx)*16 + 8, (at.y>>4+dy)*16 + 8, at.z}
			v, ok := geo.entrySurface(p)
			if !ok {
				continue
			}
			p.z = v.z
			if distance3(p, at) <= 220 && geo.canSeeTarget(p, at) {
				return true
			}
		}
	}
	return false
}
