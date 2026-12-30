package interlude

import "slices"

// Road.Leg: pin the advertised route, not a copy of the NPC's position.
type giranLeg struct {
	gate  *npc
	index int
	dest  destination
}

func (l giranLeg) landing() point { return point{l.dest.X, l.dest.Y, l.dest.Z} }

// Gate menu prices depend on real time. Budget the undiscounted price
// so the end of a discount never consumes the personal reserve.
func (l giranLeg) fare(level int32) int32 {
	if level <= 40 {
		return 0
	}
	return l.dest.Fee
}

func (s *play) giranFunds() int32 {
	reserve := int32(4000)
	if s.base().level >= 20 {
		reserve = 15000
	}
	return min(s.kitBudget(), s.count(57)-reserve)
}

func (j *giranJourney) canPay(s *play) bool {
	funds, level := s.giranFunds(), s.base().level
	for _, leg := range j.legs {
		current := s.game.gates[leg.gate.data.ID]
		if leg.index < 0 || leg.index >= len(current) || leg.dest != current[leg.index] || !leg.dest.allowed(level) ||
			funds < leg.fare(level) {
			return false
		}
		funds -= leg.fare(level)
	}
	return true
}

// Consider only reachable town gatekeepers with the actual NORMAL bypass.
// Prefer direct links, allowing one transfer where towns are not adjacent.
func (t *worldTrio) giranRoute(s *play) []giranLeg {
	return t.giranRouteBy(s, false)
}

func (t *worldTrio) giranRouteBy(s *play, cheapest bool) []giranLeg {
	var best []giranLeg
	var cost int32
	var walk float64
	level, budget := s.base().level, s.giranFunds()
	var search func(point, []giranLeg, int32, float64)
	search = func(from point, path []giranLeg, spent int32, distance float64) {
		for _, n := range t.campus.gates {
			approach := distance3(from, n.location())
			if approach > 1600 || n.data.Type != "Teleporter" || len(path) > 0 && n == path[0].gate ||
				!hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports") && !hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports NORMAL") {
				continue
			}
			if _, ok := t.g.geo.entrySurface(n.location()); !ok {
				continue
			}
			for i, d := range t.g.gates[n.data.ID] {
				l := giranLeg{n, i, d}
				if !d.allowed(level) || l.fare(level) > budget-spent {
					continue
				}
				landing := l.landing()
				if _, ok := t.g.geo.entrySurface(landing); !ok {
					continue
				}
				fare := spent + l.fare(level)
				if !giranCenter(landing) {
					if len(path) == 0 && (cheapest || len(best) != 1) && distance3(landing, from) > 1600 && t.campus.town(landing) {
						search(landing, []giranLeg{l}, fare, distance+approach)
					}
					continue
				}
				if !t.campus.town(landing) {
					continue
				}
				total := distance + approach + distance3(landing, point{82000, 148600, -3464})
				better := len(path)+1 < len(best) || len(path)+1 == len(best) && (fare < cost || fare == cost && total < walk)
				if cheapest {
					better = fare < cost || fare == cost && better
				}
				if len(best) == 0 || better {
					best, cost, walk = append(slices.Clone(path), l), fare, total
				}
			}
		}
	}
	search(position(s.selected), nil, 0, 0)
	return best
}

// GiranSquare's 120 positions, omitting the monument and its approaches.
// A reservation separates concurrent travellers before their peers appear.
func (t *worldTrio) giranSpot(s *play, from point) (point, bool) {
	return t.giranSpotExcept(s, from, point{})
}

func (t *worldTrio) giranSpotExcept(s *play, from, skip point) (point, bool) {
	var best point
	nearest := 2400.0
	for row, y := range [...]int32{147930, 148050, 148175, 148300, 148425, 148745, 148850, 148995, 149140, 149270} {
		for col := range int32(13) {
			if (row == 4 || row == 5) && col >= 4 && col <= 8 {
				continue
			}
			at := point{81200 + 117*col, y, -3464}
			d := distance3(from, at)
			if d >= nearest || at.x == skip.x && at.y == skip.y || !t.campus.town(at) {
				continue
			}
			surface, ok := t.g.geo.entrySurface(at)
			if !ok || surface.mask != 15 {
				continue
			}
			at.z = surface.z
			if !t.giranVacant(s, at) || !t.g.geo.canMoveToTarget(from, at, geoPolicy{}) {
				continue
			}
			best, nearest = at, d
		}
	}
	return best, best != (point{})
}

func (t *worldTrio) giranVacant(s *play, at point) bool {
	for _, z := range t.g.noStore {
		if z.Min <= at.z && at.z <= z.Max && z.contains(at.x, at.y) {
			return false
		}
	}
	for _, gate := range t.campus.gates {
		if distance3(gate.location(), at) < 140 {
			return false
		}
	}
	for _, n := range s.visible {
		if distance3(n.location(), at) < 140 {
			return false
		}
	}
	for _, v := range s.peers {
		if v.view != nil && distance3(v.view.point, at) < 100 {
			return false
		}
	}
	for other, j := range t.giranStalls.travel.trips {
		if other != s && distance3(j.spot, at) < 110 {
			return false
		}
	}
	for other := range t.giranStalls.active {
		if other != s && other.selected != nil && distance3(position(other.selected), at) < 110 {
			return false
		}
	}
	return true
}
