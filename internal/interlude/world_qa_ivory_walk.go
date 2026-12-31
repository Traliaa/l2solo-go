package interlude

import (
	"math"
	"slices"
	"time"
)

// A disconnected cast is gone. Possession of 3053 proves neither payment
// nor completion of Escape. Use ordinary movement from the saved position.
// The eastern ramp and western approach to Oren cross tiles 22_18 and 22_19.
var qaIvoryRoad = [...]point{
	{84584, 21992, -5288}, {85416, 20392, -5280}, {86696, 19112, -5264},
	{87592, 18216, -5256}, {87720, 18024, -5256}, {87528, 17576, -5256},
	{87848, 16488, -5256}, {88168, 14696, -5256}, {89256, 13288, -5288},
	{89896, 12648, -5120}, {90792, 12776, -4960}, {91304, 13288, -4792},
	{91944, 14568, -4504}, {92456, 16232, -4096}, {92712, 17000, -3944},
	{92712, 18792, -3600}, {92712, 20584, -3592}, {92712, 22376, -3352},
	{92712, 23208, -3312}, {91432, 24488, -3528}, {91368, 24680, -3528},
	{90088, 25960, -3648}, {89320, 26600, -3656}, {88680, 27688, -3584},
	{87400, 28968, -3560}, {86120, 30248, -3848}, {86568, 31336, -3744},
	{85352, 32552, -3360}, {84136, 33768, -2904}, {82856, 35048, -2600},
	{81064, 35304, -2640}, {80872, 35304, -2640}, {79976, 36904, -2528},
	{80104, 38504, -2584}, {80232, 38504, -2584}, {80360, 38632, -2584},
	{80360, 38760, -2616}, {79720, 40424, -2320}, {79400, 42024, -3144},
	{79592, 43816, -3096}, {79592, 45608, -3160}, {79080, 46632, -2808},
	{79080, 47784, -2592}, {79848, 49128, -2304}, {79848, 50664, -3192},
	{78760, 52008, -2880}, {78696, 52456, -2720}, {78504, 54056, -2960},
	{78504, 54568, -2912}, {78632, 56360, -2728}, {77544, 56936, -2992},
	{75752, 56552, -2936}, {74664, 56872, -2808}, {74600, 56872, -2776},
	{74664, 56744, -2712}, {75880, 55400, -2344}, {76264, 54888, -2288},
	{76520, 54632, -2240}, {77032, 54376, -2144}, {78824, 54440, -1720},
	{79912, 54376, -1552}, {80232, 54632, -1552}, {80232, 55208, -1552},
	{79656, 56616, -1512}, {79592, 56552, -1512}, {79528, 56616, -1512}, {79656, 56808, -1512},
}

// The western spawn areas join the same ramp from the north of the tower.
var qaIvoryWest = [...]point{
	{81480, 15544, -5288}, {82760, 14264, -5256}, {83144, 14072, -5264},
	{84808, 13304, -5256}, {86600, 13304, -5256}, {87752, 13304, -5280},
	qaIvoryRoad[8],
}

// Outside the basin only resume close to an actual leg, on the same
// surface. A nearby road above or below the player is not a continuation.
func (r *region) qaRoadIndex(at point, road []point) int {
	best, index := 97., -1
	for i := len(road) - 1; i >= 1; i-- {
		a, b := road[i-1], road[i]
		dx, dy := float64(b.x-a.x), float64(b.y-a.y)
		u := math.Max(0, math.Min(1, (float64(at.x-a.x)*dx+float64(at.y-a.y)*dy)/(dx*dx+dy*dy)))
		p := point{a.x + int32(math.Round(dx*u)), a.y + int32(math.Round(dy*u)), a.z + int32(float64(b.z-a.z)*u)}
		if distance2(p, at) > 96 {
			continue
		}
		l, ok := r.nearest(p)
		if !ok || absDelta(l.z, at.z) > 96 {
			continue
		}
		if distance3(at, b) < 8 {
			return i + 1
		}
		if d := distance2(p, at); d < best {
			best, index = d, i
		}
	}
	return index
}

func (r *region) qaRoadClick(from point, road []point) (point, bool) {
	start := r.qaRoadIndex(from, road)
	limit := 1900.
	end := start
	if start < 0 {
		if !qaIvoryFloor(from) {
			return point{}, false
		}
		start, end, limit = 0, len(road)-1, 3000
	}
	if start >= len(road) {
		return point{}, false
	}
	for i := end; i >= start; i-- {
		to := road[i]
		if d := distance3(from, to); d < 8 || d > limit {
			continue
		}
		if r.qaWalkSegment(from, to) {
			return to, true
		}
	}
	return point{}, false
}

// A restored stack cannot tell us whether the last session consumed
// a scroll. Never replay UseItem for a book already present on login.
func (s *play) qaResumeIvory() {
	if s.qaPilot && s.selected != nil && s.selected.ClassID == 5 && s.count(holyBookID) > 0 {
		s.qaTravel.holyOnFoot = true
	}
}

func (r *region) qaIvoryTurnHome(from point) (point, bool) {
	if to, ok := r.qaRoadClick(from, qaIvoryRoad[:]); ok {
		return to, true
	}
	if qaIvoryFloor(from) {
		if to, ok := r.qaRoadClick(from, qaIvoryWest[:]); ok {
			return to, true
		}
		return r.qaIvoryJoin(from)
	}
	return point{}, false
}

func (t *huntingParty) qaIvoryWalk(s *play, now time.Time) bool {
	if !s.qaPilot || len(t.members) != 1 || !s.worldBot || !s.ownsCharacter() || s.selected.ClassID != 5 || s.count(holyBookID) < 1 || !s.qaTravel.holyOnFoot && s.count(736) != 0 ||
		s.qaSavingForTrial() || s.qaHunting(now) || !s.partyReady(now) || s.auto != nil || s.closingOn != nil || len(s.move.path)+len(s.move.remaining) > 0 ||
		t.campus == nil || !t.safeDeparture() || s.controlled(now, true) {
		return false
	}
	v := s.nextLesson()
	return v.ID == 262 && v.Level == 1 && t.campus.qaOrenLessons(s, qaIvoryRoad[0])
}

// Try a single local detour around a rock or pillar. Both legs must be
// open, including the onward connection to a known path. No recursive search.
func (r *region) qaIvoryJoin(from point) (point, bool) {
	for _, d := range [...]int32{192, 416, 800, 1248} {
		for _, offset := range [...][2]int32{{0, d}, {0, -d}, {d, 0}, {-d, 0}, {-d, d}, {-d, -d}, {d, -d}, {d, d}} {
			at := point{from.x + offset[0], from.y + offset[1], from.z}
			l, ok := r.nearest(at)
			if !ok {
				continue
			}
			at.z = l.z
			if !qaIvoryFloor(at) || !r.qaWalkSegment(from, at) {
				continue
			}
			if _, ok := r.qaRoadClick(at, qaIvoryRoad[:]); !ok {
				if _, ok = r.qaRoadClick(at, qaIvoryWest[:]); !ok {
					continue
				}
			}
			return at, true
		}
	}
	// A rock face may allow only one outgoing cell. Try one bounded
	// terrain search, verifying the complete connection before the first click.
	var closest point
	best := 4000.
	for _, route := range [][]point{qaIvoryRoad[:], qaIvoryWest[:]} {
		for _, v := range route {
			if d := distance3(from, v); qaIvoryFloor(v) && d > 8 && d < best {
				best, closest = d, v
			}
		}
	}
	if closest == (point{}) {
		return point{}, false
	}
	turns := r.huntPath(from, closest)
	if !r.validHuntRoute(from, closest, turns, 32) {
		return point{}, false
	}
	at := from
	for _, to := range turns {
		if !r.qaWalkSegment(at, to) {
			return point{}, false
		}
		at = to
	}
	return turns[0], true
}
func (r *region) qaWalkSegment(from, to point) bool {
	if distance2(from, to) < 1 || distance2(from, to) > 3000 {
		return false
	}
	l, ok := r.entrySurface(to)
	if !ok || l.z != to.z || !r.canMoveToTarget(from, to, geoPolicy{}) {
		return false
	}
	if dest := r.destinations(from, to); len(dest) != 1 || dest[0] != to {
		return false
	}
	path := r.segment(from, to)
	return len(path) > 0 && r.huntSegmentOK(path)
}

// Check the remaining journey before committing to a long optional walk.
// The itinerary lives only in this trip. A new login starts at the saved
// position, never at the planned end of the last click.
func (t *huntingParty) qaIvoryTrip(s *play, now time.Time) *courseTrip {
	if !t.qaIvoryWalk(s, now) {
		return nil
	}
	at := position(s.selected)
	goal := qaIvoryRoad[len(qaIvoryRoad)-1]
	if at == goal {
		return nil
	}
	r := s.game.geo
	var route []point
	for at != goal {
		if len(route) >= len(qaIvoryRoad)+len(qaIvoryWest)+8 {
			return nil
		}
		next, ok := r.qaIvoryTurnHome(at)
		if !ok || slices.Contains(route, next) {
			return nil
		}
		route = append(route, next)
		at = next
	}
	for _, n := range t.campus.teachers[5] {
		if n != nil && n.data != nil && n.data.Type == "Trainer" && distance3(goal, n.location()) <= 220 && r.canSeeTarget(goal, n.location()) && qaMerchantFloor(r, n.location()) {
			return &courseTrip{actor: s, ivoryWalk: route, until: now.Add(14 * time.Minute)}
		}
	}
	return nil
}

// Send exactly one MoveToLocation. A rejected packet can return nil,
// so verify that the server actually started movement before advancing.
func (t *huntingParty) qaIvoryPulse(now time.Time) (bool, error) {
	trip := t.trip
	s := trip.actor
	from := position(s.selected)
	if len(trip.ivoryWalk) > 0 && t.qaIvoryWalk(s, now) {
		to := trip.ivoryWalk[0]
		if s.game.geo.qaWalkSegment(from, to) {
			if err := s.processAt(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now); err != nil {
				return true, err
			}
			if len(s.move.path) > 0 {
				trip.ivoryWalk = trip.ivoryWalk[1:]
				return true, nil
			}
		}
	}
	t.trip = nil
	t.nextCourse = now
	if len(trip.ivoryWalk) > 0 {
		t.nextCourse = now.Add(10 * time.Second)
	}
	t.fieldLevel = 0
	return false, nil
}
