//go:build siegepreview

package interlude

import (
	sp "l2solo/internal/siegepreview"
	"sync"
)

// Only immutable ground traces are reusable. Doors and zone access are
// checked separately on every request. Never reverse a directed ray.
type siegeRays struct {
	mu           sync.Mutex
	results      map[[2]sp.Point]bool
	hits, traces int
}

func (g siegeTerrain) Sight(a, b sp.Point, door int64) bool {
	if g.layout.Blocks(g.battle, a, b, door) {
		return false
	}
	cache := g.rays
	key := [2]sp.Point{a, b}
	if cache != nil {
		cache.mu.Lock()
		v, ok := cache.results[key]
		if ok {
			cache.hits++
			cache.mu.Unlock()
			return v
		}
		cache.traces++
		cache.mu.Unlock()
	}
	x, ok := g.locate(a)
	if !ok {
		return false
	}
	y, ok := g.locate(b)
	if !ok {
		return false
	}
	visible := g.geo.canSeeTarget(x, y)
	if cache != nil {
		cache.mu.Lock()
		if cache.results == nil {
			cache.results = make(map[[2]sp.Point]bool)
		}
		// Limit growth on long, dense battles. Cold misses simply retrace.
		if len(cache.results) >= 1024 {
			clear(cache.results)
		}
		cache.results[key] = visible
		cache.mu.Unlock()
	}
	return visible
}
