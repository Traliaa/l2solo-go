//go:build siegepreview

package interlude

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"path/filepath"

	p "l2solo/internal/bots/population"
	sp "l2solo/internal/siegepreview"
)

// OpenSiegeTerrain loads only the requested CT0 tiles for an offline simulation.
func OpenSiegeTerrain(dir string, tiles ...[2]int32) (sp.Terrain, error) {
	if dir == "" || len(tiles) == 0 {
		return nil, errors.New("missing siege terrain")
	}
	r := &region{tiles: map[[2]int32]*region{}}
	for _, key := range tiles {
		tile, err := loadTile(filepath.Join(dir, fmt.Sprintf("%d_%d.l2j", key[0], key[1])))
		if err != nil {
			return nil, err
		}
		r.tiles[key] = tile
	}
	return siegeTerrain{geo: r}, nil
}

type siegeTerrain struct {
	pool   *sp.RoutePool
	stop   <-chan struct{}
	geo    *region
	layout sp.CastleMap
	battle *p.SiegeBattle
}

func (g siegeTerrain) Bind(m sp.CastleMap, b *p.SiegeBattle) sp.Surface {
	g.layout = m
	g.battle = b
	if g.pool != nil {
		return g.asyncSurface()
	}
	return g
}
func (g siegeTerrain) locate(v sp.Point) (point, bool) {
	if !(math.Abs(v.X) <= 655360 && math.Abs(v.Y) <= 655360 && math.Abs(v.Z) <= 32767) {
		return point{}, false
	}
	q := point{int32(math.Round(v.X)), int32(math.Round(v.Y)), int32(math.Round(v.Z))}
	floor, ok := g.geo.nearest(q)
	if !ok || floor.mask == 0 || absDelta(floor.z, q.z) > 64 {
		return point{}, false
	}
	q.z = floor.z
	return q, true
}
func siegeCoords(q point) sp.Point {
	return sp.Point{X: float64(q.x), Y: float64(q.y), Z: float64(q.z)}
}
func (g siegeTerrain) Floor(a, b sp.Point) (sp.Point, bool) {
	x, ok := g.locate(a)
	if !ok {
		return sp.Point{}, false
	}
	y, ok := g.locate(b)
	if !ok || g.layout.Blocks(g.battle, siegeCoords(x), siegeCoords(y), 0) {
		return sp.Point{}, false
	}
	end, ok := g.geo.trace(x, y, geoPolicy{}, false)
	return siegeCoords(end), ok
}
func (g siegeTerrain) Straight(a, b sp.Point) bool { _, ok := g.Floor(a, b); return ok }
func (g siegeTerrain) Visible(a, b sp.Point) bool  { return g.Sight(a, b, 0) }
func (g siegeTerrain) Sight(a, b sp.Point, door int64) bool {
	x, ok := g.locate(a)
	if !ok {
		return false
	}
	y, ok := g.locate(b)
	return ok && !g.layout.Blocks(g.battle, a, b, door) && g.geo.canSeeTarget(x, y)
}
func (g siegeTerrain) Next(a, b sp.Point, limit int) (sp.Point, bool) {
	x, ok := g.locate(a)
	if !ok || limit <= 0 {
		return sp.Point{}, false
	}
	y, ok := g.locate(b)
	if !ok {
		return sp.Point{}, false
	}
	return g.layerStep(x, y, min(limit, 120000))
}

// Preserve distinct Z layers at the same cell. A tower platform may sit
// directly above the route to its own stairs. Recheck every edge against
// the current door state and collapse the first straight part of the path.
func (g siegeTerrain) layerStep(from, to point, limit int) (sp.Point, bool) {
	cell := func(q point) point { return point{q.x >> 4, q.y >> 4, q.z} }
	center := func(q point) point { return point{q.x*16 + 8, q.y*16 + 8, q.z} }
	goal := cell(to)
	start := &node{point: cell(from)}
	seen := map[point]*node{start.point: start}
	var queue frontier
	heap.Push(&queue, start)
	// On a long regional route the best reached cell is a waypoint.
	// Local siege paths still require a complete route to the goal.
	start.h = heuristic(start.point, goal)
	best := start
	regional := g.geo.lookup != nil && start.h > 80
	stride := 8.
	if regional {
		limit = min(limit, 6000)
		stride = 32
	}
	for len(queue) > 0 && limit > 0 {
		if limit%128 == 0 {
			select {
			case <-g.stop:
				return sp.Point{}, false
			default:
			}
		}
		limit--
		cur := heap.Pop(&queue).(*node)
		cur.closed = true
		if cur.h < best.h {
			best = cur
		}
		if cur.point == goal {
			best = cur
			break
		}
		a := center(cur.point)
		for _, dir := range [][2]int32{{1, 0}, {0, 1}, {-1, 0}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			x, y := cur.x+dir[0], cur.y+dir[1]
			b := point{x*16 + 8, y*16 + 8, cur.z}
			floor, ok := g.geo.nearest(b)
			if !ok || floor.mask == 0 || absDelta(floor.z, cur.z) > maxStep {
				continue
			}
			b.z = floor.z
			key := cell(b)
			next := seen[key]
			cost := cur.g + heuristic(cur.point, key)
			if next != nil && (next.closed || next.g <= cost) {
				continue
			}
			if !g.geo.cross(cur.x, cur.y, cur.z, x, y) || g.layout.Blocks(g.battle, siegeCoords(a), siegeCoords(b), 0) {
				continue
			}
			if next == nil {
				next = &node{point: key, slot: -1, h: heuristic(key, goal)}
				seen[key] = next
			}
			next.parent = cur
			next.g = cost
			if next.slot < 0 {
				heap.Push(&queue, next)
			} else {
				heap.Fix(&queue, next.slot)
			}
		}
	}
	if best.point == goal || regional && best != start {
		for n := best; n.parent != nil; n = n.parent {
			if n.parent != start && (absDelta(n.z, from.z) > 40 || heuristic(n.point, start.point) > stride) {
				continue
			}
			if q, ok := g.Floor(siegeCoords(from), siegeCoords(center(n.point))); ok {
				return q, true
			}
		}
	}
	return sp.Point{}, false
}

// Only the uncharged, physical preview uses the CT0 physical formula.
func (g siegeTerrain) Damage(attack, power, defence float64) int64 {
	return int64(physicalSkillDamage(attack, power, 1, defence, 1, false))
}
