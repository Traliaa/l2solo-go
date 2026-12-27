//go:build siegepreview

package interlude

import (
	sp "l2solo/internal/siegepreview"
	"math"
	"slices"
)

// QuestRoute uses a separate node per layer. A partial approach to a wall
// cannot stand in for a route to the next floor.
func (g siegeTerrain) QuestRoute(from, to sp.Point, radius float64) []sp.Point {
	if g.stop != nil && g.geo.lookup != nil {
		g.geo = localTiles(g.geo.lookup)
	}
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
	search := routeSearch{pages: make(map[[2]int32]*routePage)}
	first := cell(a)
	search.offer(search.add(search.cell(first.x, first.y), first, 0))
	for len(search.open) > 0 && limit > 0 {
		if limit%128 == 0 {
			select {
			case <-g.stop:
				return nil
			default:
			}
		}
		limit--
		id := search.pop()
		cur := search.node(id)
		here := center(cur.point)
		if cur.point == goal || absDelta(cur.z, b.z) <= 64 && heuristic(cur.point, goal)*16 <= radius-32 && g.Sight(siegeCoords(here), siegeCoords(b), 0) {
			var path []point
			for n := cur; n.parent != 0; n = search.node(n.parent) {
				path = append(path, center(n.point))
			}
			slices.Reverse(path)
			if cur.point == goal || len(path) == 0 {
				path = append(path, b)
			}
			return g.smoothQuest(a, path)
		}
		// Cardinal edges use the source NSWE mask. Read it once per expansion.
		source, ok := g.geo.nearest(here)
		if !ok {
			continue
		}
		for _, d := range [...]struct {
			dx, dy int32
			mask   byte
		}{{1, 0, 1}, {0, 1, 4}, {-1, 0, 2}, {0, -1, 8}} {
			if source.mask&d.mask == 0 {
				continue
			}
			next := point{cur.x + d.dx, cur.y + d.dy, cur.z}
			head := search.cell(next.x, next.y)
			candidate := *head
			// An already visited node at precisely this height needs no layer lookup.
			if candidate == 0 || search.node(candidate).z != cur.z {
				floor, ok := g.geo.nearest(center(next))
				if !ok || floor.mask == 0 || floor.z-cur.z > maxStep {
					continue
				}
				next.z = floor.z
				for candidate != 0 && search.node(candidate).z != next.z {
					candidate = search.node(candidate).lower
				}
			}
			cost := cur.cost + 1
			if candidate != 0 {
				v := search.node(candidate)
				if v.slot == -2 || cost >= v.cost {
					continue
				}
			}
			if g.layout.Blocks(g.battle, siegeCoords(here), siegeCoords(center(next)), 0) {
				continue
			}
			if candidate == 0 {
				candidate = search.add(head, next, score(next))
			}
			v := search.node(candidate)
			v.cost = cost
			v.parent = id
			search.offer(candidate)
		}
	}
	return nil
}
func (g siegeTerrain) smoothQuest(a point, path []point) []sp.Point {
	from := siegeCoords(a)
	var out []sp.Point
	for len(path) > 0 {
		select {
		case <-g.stop:
			return nil
		default:
		}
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
