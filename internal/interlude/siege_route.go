//go:build siegepreview

package interlude

import (
	"container/heap"
	sp "l2solo/internal/siegepreview"
	"math"
	"slices"
)

// QuestRoute uses a separate node per layer. A partial approach to a wall
// cannot stand in for a route to the next floor.
func (g siegeTerrain) QuestRoute(from, to sp.Point, radius float64) []sp.Point {
	a, ok := g.locate(from)
	if !ok {
		return nil
	}
	b, ok := g.locate(to)
	if !ok {
		return nil
	}

	if math.Hypot(float64(a.x-b.x), float64(a.y-b.y)) < 96 && absDelta(a.z, b.z) <= 48 && g.Straight(from, to) {
		return []sp.Point{siegeCoords(b)}
	}
	return g.questSearch(a, b, radius, 1200000)
}

// Like GeodataEngine.stepTo, the climb limit applies to upward steps.
// Downhill edges are directional. Never reverse a saved path for the return.
func (g siegeTerrain) questSearch(a, b point, radius float64, limit int) []sp.Point {
	cell := func(p point) point { return point{p.x >> 4, p.y >> 4, p.z} }
	center := func(p point) point { return point{p.x*16 + 8, p.y*16 + 8, p.z} }
	goal := cell(b)
	score := func(p point) float64 {
		return 2.5*math.Hypot(float64(p.x-goal.x), float64(p.y-goal.y)) + float64(absDelta(p.z, goal.z))*.8
	}
	start := &node{point: cell(a)}
	seen := map[point]*node{start.point: start}
	var open frontier
	heap.Push(&open, start)

	for len(open) > 0 && limit > 0 {
		limit--
		cur := heap.Pop(&open).(*node)
		cur.closed = true
		here := center(cur.point)
		if cur.point == goal || absDelta(cur.z, b.z) <= 64 && heuristic(cur.point, goal)*16 <= radius-32 && g.Sight(siegeCoords(here), siegeCoords(b), 0) {
			var path []point
			for n := cur; n.parent != nil; n = n.parent {
				path = append(path, center(n.point))
			}
			slices.Reverse(path)
			if cur.point == goal || len(path) == 0 {
				path = append(path, b)
			}
			return g.smoothQuest(a, path)
		}
		for _, d := range [][2]int32{{1, 0}, {0, 1}, {-1, 0}, {0, -1}} {
			next := point{cur.x + d[0], cur.y + d[1], cur.z}
			floor, ok := g.geo.nearest(center(next))
			if !ok || floor.mask == 0 || floor.z-cur.z > maxStep {
				continue
			}
			next.z = floor.z
			v := seen[next]
			cost := cur.g + 1
			if v != nil && (v.closed || cost >= v.g) {
				continue
			}
			if !g.geo.cross(cur.x, cur.y, cur.z, next.x, next.y) || g.layout.Blocks(g.battle, siegeCoords(here), siegeCoords(center(next)), 0) {
				continue
			}
			if v == nil {
				v = &node{point: next, slot: -1, h: score(next)}
				seen[next] = v
			}
			v.g = cost
			v.parent = cur
			if v.slot < 0 {
				heap.Push(&open, v)
			} else {
				heap.Fix(&open, v.slot)
			}
		}
	}

	return nil
}

func (g siegeTerrain) smoothQuest(a point, path []point) []sp.Point {
	from := siegeCoords(a)
	var out []sp.Point
	for len(path) > 0 {
		end := -1
		for i := 0; i < len(path) && i < 6; i++ {
			if absDelta(a.z, path[i].z) > 48 && i > 0 {
				break
			}
			if g.Straight(from, siegeCoords(path[i])) {
				end = i
			}
		}
		if end < 0 {
			return nil
		}
		a = path[end]
		from = siegeCoords(a)
		out = append(out, from)
		path = path[end+1:]
	}
	return out
}
