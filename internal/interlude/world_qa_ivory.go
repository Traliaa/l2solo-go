package interlude

import "time"

// CT0 Oren/IvoryTower.xml. The lower hunting floor is not the bridge.
// Bound the recovery policy to the six ordinary Stone Golem zones.
func qaIvoryFloor(at point) bool {
	return at.x >= 79000 && at.x <= 92000 && at.y >= 9500 && at.y <= 22900 && at.z >= -5550 && at.z <= -5000
}

// Local 22_18 samples from the southern bridge down to oren29_2218_27.
// These are intermediate walk clicks, not spawns or teleport destinations.
// The descent near Y=22400 does not have a verified reverse path.
var qaIvoryBridge = [...]point{
	{85336, 16200, -3672}, {85336, 17224, -3544}, {85336, 18248, -3592}, {85336, 19272, -3784},
	{85336, 20296, -3784}, {85336, 21320, -3632}, {85336, 22344, -3512}, {85336, 23368, -3520},
	{85336, 24088, -3632}, {84584, 24088, -3560}, {84584, 23912, -3584}, {84584, 23432, -4264},
	{84584, 22952, -4752}, {84584, 22472, -5128}, {84584, 21992, -5288},
}

func (r *region) qaIvoryTurn(from point) (point, bool) {
	if qaIvoryFloor(from) {
		return point{}, false
	}
	return r.qaRouteTurn(from, qaIvoryBridge[:])
}

// A spontaneous nearby kill remains valid even when the character has
// already entered the basin without a scroll.
func (s *play) qaCanApproachIvory(to point, now time.Time) bool {
	if !qaIvoryFloor(to) || qaIvoryFloor(position(s.selected)) {
		return true
	}
	return validTownScroll(s.findItem(736)) && s.canTownScroll(now)
}

// All ordinary return points must have an advertised Paladin teacher
// inside the same walking budget used by qaLessonDistance. The item
// handler still chooses the actual town point at cast completion.
func (m *courseMap) qaOrenLessons(s *play, at point) bool {
	name := s.game.restart.townName(at, 0)
	if name != "oren_castle_town" || s.game.geo == nil {
		return false
	}
	found := false
	for _, origin := range s.game.restart.towns[name] {
		if _, ok := s.game.geo.entrySurface(origin); !ok {
			continue
		}
		nearby := false
		for _, n := range m.teachers[5] {
			if n == nil || n.data == nil || n.data.Type != "Trainer" || !qaMerchantFloor(s.game.geo, n.location()) {
				continue
			}
			if distance3(origin, n.location())+60 <= 120*float64(s.speed()) {
				nearby = true
				break
			}
		}
		if !nearby {
			return false
		}
		found = true
	}
	return found
}

// Do not consume a scroll unless the book and SP are already available.
// Training and travel use the standard commands on separate pulses.
func (t *huntingParty) qaHolyRecall(s *play, now time.Time) bool {
	if !s.qaPilot || len(t.members) != 1 || !s.worldBot || !s.ownsCharacter() || s.selected.ClassID != 5 ||
		!qaIvoryFloor(position(s.selected)) || s.count(holyBookID) < 1 || !validTownScroll(s.findItem(736)) ||
		s.qaTravel.holyOnFoot || now.Before(s.qaTravel.holyRecall) || s.qaSavingForTrial() || s.qaHunting(now) || !s.partyReady(now) ||
		s.auto != nil || s.closingOn != nil || len(s.move.path)+len(s.move.remaining) > 0 || !t.safeDeparture() {
		return false
	}
	v := s.nextLesson()
	return v.ID == 262 && v.Level == 1 && t.campus != nil && t.campus.qaOrenLessons(s, position(s.selected)) && s.canTownScroll(now)
}

// An optional hunt cannot spend the stock reserve. In particular, the
// generic distance heuristic may substitute Skyshadow Meadow if the
// character cannot afford Valentina's actual Ivory Tower destination.
func (m *courseMap) qaIvoryLeg(s *play, to point, now time.Time) (*npc, int, bool) {
	gate, index := m.gate(s, to, now)
	if gate == nil {
		// Near Oren, defer a missing or rejected gate instead of attempting
		// a cross-country walk to the bottom of the basin.
		return nil, 0, distance3(position(s.selected), point{82992, 53171, -1492}) > 12000
	}
	d := s.game.gates[gate.data.ID][index]
	if gate.data.ID == 30177 && (point{d.X, d.Y, d.Z}) != (point{85391, 16228, -3640}) {
		return nil, 0, false
	}
	if fee := d.cost(s.base().level, now); fee > 0 && fee > s.qaBookBudget(now, 0) {
		return nil, 0, false
	}
	return gate, index, true
}
