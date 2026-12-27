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
func (g asyncSurface) PollRoute(from, to sp.Point, radius float64, urgent bool) ([]sp.Point, sp.RouteState) {
	return g.pool.Poll(g.frozen, g.geometry, from, to, radius, urgent)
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
