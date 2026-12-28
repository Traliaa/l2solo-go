//go:build siegepreview

package interlude

import (
	"fmt"
	"io/fs"
	p "l2solo/internal/bots/population"
	sp "l2solo/internal/siegepreview"
)

// The caller owns the pool and must close it after the last tick.
func OpenAsyncRegionalTerrain(data fs.FS, dir string, workers int) (sp.RegionalTerrain, *sp.RoutePool, error) {
	tr, err := OpenRegionalTerrain(data, dir)
	if err != nil {
		return tr, nil, err
	}
	g := tr.Terrain.(siegeTerrain)
	g.pool = sp.NewRoutePool(workers, 128)
	tr.Terrain = g
	return tr, g.pool, nil
}

type asyncSurface struct {
	siegeTerrain
	frozen   siegeTerrain
	geometry string
}

func (g siegeTerrain) asyncSurface() sp.Surface {
	// Only closed barriers affect Blocks. Copy their coordinates and
	// discard all mutable battle and layout references before submission.
	q := siegeTerrain{geo: g.geo, battle: &p.SiegeBattle{}, stop: g.pool.Done()}
	for _, gate := range g.layout.Gates {
		if g.battle == nil || !g.battle.Doors[gate.ID].Open {
			q.layout.Gates = append(q.layout.Gates, gate)
		}
	}
	return asyncSurface{g, q, fmt.Sprint(q.layout.Gates)}
}
func (g asyncSurface) MarchBudget() int { return g.pool.Stats().MarchBudget() }
func (g asyncSurface) PollRoute(from, to sp.Point, radius float64, priority sp.RoutePriority) ([]sp.Point, sp.RouteState) {
	return g.pool.Poll(g.frozen, g.geometry, from, to, radius, priority)
}

// Local combat needs a reachable partial step even when the target is
// behind a barrier. Keep the layerStep algorithm and cache namespace separate.
type combatStep struct{ terrain siegeTerrain }

func (s combatStep) QuestRoute(a, b sp.Point, _ float64) []sp.Point {
	g := s.terrain
	if g.geo.lookup != nil {
		g.geo = localTiles(g.geo.lookup)
	}
	q, ok := g.Next(a, b, 54000)
	if !ok {
		return nil
	}
	return []sp.Point{q}
}
func (g asyncSurface) PollCombat(a, b sp.Point) ([]sp.Point, sp.RouteState) {
	return g.pool.Poll(combatStep{g.frozen}, "step:"+g.geometry, a, b, 0, sp.CombatRoute)
}

// A search usually spans only one or two tiles. Avoid taking the global
// LRU mutex per expanded edge. Tiles stay immutable after eviction.
func localTiles(get func([2]int32) *region) *region {
	tiles := make(map[[2]int32]*region)
	return &region{lookup: func(k [2]int32) *region {
		tile, ok := tiles[k]
		if !ok {
			tile = get(k)
			if len(tiles) >= 8 {
				clear(tiles)
			}
			tiles[k] = tile
		}
		return tile
	}}
}
