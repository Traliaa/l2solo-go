package interlude

import (
	"container/heap"
	"math"
	"time"
)

// Owned by the worldTrio loop. A rejected click must not repeat a costly
// path search every tick for every member standing at the same obstacle.
type huntWalk struct {
	defense    *bartzFieldThreat
	farm       *bartzFarmLeg
	goal, from point
	via        point
	remaining  []point
	routed     bool
	retry      time.Time
	attempts   int
}

func (w *huntWalk) waypoint(geo *region, from, goal point, now time.Time) (point, bool) {
	// Reuse a route only from the exact previous landing and for the
	// same destination. A changed field, missed corner or blocked edge replans.
	if w.routed && from == w.via && goal == w.goal && len(w.remaining) > 0 {
		next := w.remaining[0]
		if next != from && geo.canMoveToTarget(from, next, geoPolicy{}) {
			w.remaining = routeTail(w.remaining)
			w.from, w.via = from, next
			w.retry = now.Add(2 * time.Second)
			return next, true
		}
	}
	// Arrival at a short stair or corner is progress, even inside the
	// retry radius for rejected clicks.
	if w.routed && from == w.via || distance3(goal, w.goal) > 240 || distance3(from, w.from) > 120 {
		*w = huntWalk{goal: goal, from: from}
	}
	if now.Before(w.retry) {
		return point{}, false
	}
	w.routed = false
	w.remaining = nil
	w.retry = now.Add(2 * time.Second)
	w.attempts++
	d := distance2(from, goal)
	if d <= 2400 && absDelta(from.z, goal.z) > 64 && !geo.canMoveToTarget(from, goal, geoPolicy{}) {
		if path := geo.huntPath(from, goal); len(path) > 0 {
			w.via, w.routed = path[0], path[0] != from
			w.goal = goal
			w.remaining = routeTail(path)
			return path[0], true
		}
	}
	if d < 1 {
		return point{}, false
	}
	// A long click projected onto a cliff or a different floor may never
	// acquire a path. Try shorter steps on the current layer, then fan out.
	angle := math.Atan2(float64(goal.y-from.y), float64(goal.x-from.x))
	step := func(a, length float64) point {
		return point{from.x + int32(math.Round(length*math.Cos(a))), from.y + int32(math.Round(length*math.Sin(a))), from.z}
	}
	dest := goal
	if d > 2400 {
		dest = step(angle, 2400)
	}
	if w.attempts == 1 {
		if layer, ok := geo.nearest(dest); ok && layer.mask != 0 {
			dest.z = layer.z
			if d <= 2400 || distance2(geo.getValidLocation(from, dest, geoPolicy{pathfinding: true}), dest) < 30 {
				return dest, true
			}
		}
	}
	if via, ok := huntDetour(geo, from, goal); ok {
		return via, true
	}
	sign := 1.
	if w.attempts%2 != 0 {
		sign = -1
	}
	for _, turn := range []float64{0, 30, -30, 60, -60, 90, -90, 120, -120, 150, -150, 180} {
		p := step(angle+sign*turn*math.Pi/180, min(900, max(180, d)))
		v := geo.getValidLocation(from, p, geoPolicy{avoidObstructed: true, pathfinding: true})
		if distance2(from, v) >= 140 && (turn != 0 || distance3(v, goal) < distance3(from, goal)) {
			return v, true
		}
	}
	// In a narrow door no ray may be long enough. Ask the normal
	// movement handler for a shorter path around the corner.
	return step(angle, min(d, 480)), true
}

// Drop the backing array when the final waypoint is consumed.
func routeTail(path []point) []point {
	if len(path) < 2 {
		return nil
	}
	return path[1:]
}

type fieldSurvey struct {
	next, until    time.Time
	checkDepletion time.Time
	last, avoid    point
	empty          int
}

// Like C4 groundLook, count completed empty scans, not game ticks.
// Movement and combat are progress. A rejected patch is temporary.
func (v *fieldSurvey) scan(now time.Time, from, home point, busy bool) bool {
	if busy || distance3(v.last, from) > 100 {
		v.last = from
		v.empty = 0
		v.next = now.Add(4 * time.Second)
		return false
	}
	if now.Before(v.next) {
		return false
	}
	v.next = now.Add(4 * time.Second)
	v.empty++
	if v.empty < 3 {
		return false
	}
	v.empty = 0
	v.avoid = home
	v.until = now.Add(time.Minute)
	return true
}

func (t *huntingParty) scattered() bool {
	for i, s := range t.members {
		for _, other := range t.members[:i] {
			if distance3(position(s.selected), position(other.selected)) > 1200 {
				return true
			}
		}
	}
	return false
}

// A session restored in town has no remembered hunting field. Rejoin
// actual companions, not the character creation point.
func (t *huntingParty) rendezvous(away *play) point {
	for _, s := range t.members {
		if s != away {
			return position(s.selected)
		}
	}
	return t.home
}

// Use the same directional edges as CT0. Prefer a reachable intermediate
// cell over two alternating blind clicks at opposite sides of a wall.
func huntDetour(r *region, from, goal point) (point, bool) {
	a := point{from.x >> 4, from.y >> 4, from.z}
	b := point{goal.x >> 4, goal.y >> 4, goal.z}
	s := search{r: r, target: b, baseX: a.x - 128, baseY: a.y - 128, size: 256, nodes: make(map[int32]*node)}
	start := s.get(a.x, a.y, a.z)
	if start == nil {
		return point{}, false
	}
	best := start
	score := heuristic(a, b)
	heap.Push(&s.open, start)
	for i := 0; i < 7000 && len(s.open) > 0; i++ {
		cur := heap.Pop(&s.open).(*node)
		cur.closed = true
		if cur.mask != 0 && cur.h < score && cur != start {
			best, score = cur, cur.h
			if score < 4 || distance2(point{cur.x*16 + 8, cur.y*16 + 8, cur.z}, from) > 1150 {
				break
			}
		}
		s.neighbors(cur)
	}
	if best == start || heuristic(a, b)-score < 5 {
		return point{}, false
	}
	return point{best.x*16 + 8, best.y*16 + 8, best.z}, true
}
