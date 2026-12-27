//go:build siegepreview

package interlude

import (
	"fmt"
	"io/fs"
	sp "l2solo/internal/siegepreview"
	"path/filepath"
	"sync"
)

// OpenRegionalTerrain shares immutable tiles between simulations. Missing and
// corrupt files are impassable. Reopen after changing the data pack.
func OpenRegionalTerrain(data fs.FS, dir string) (sp.RegionalTerrain, error) {
	a, err := sp.ReadAcademy(data)
	if err != nil {
		return sp.RegionalTerrain{}, err
	}
	r, err := sp.ReadRegions(data)
	if err != nil {
		return sp.RegionalTerrain{}, err
	}
	tiles := &tileCache{dir: dir}
	g := siegeTerrain{geo: &region{lookup: tiles.get}}
	return sp.RegionalTerrain{TrainingTerrain: sp.TrainingTerrain{Terrain: g, Academy: a}, RegionIndex: r}, nil
}

type tileCache struct {
	loading map[[2]int32]chan struct{}
	mu      sync.Mutex
	dir     string
	entries [12]struct {
		key  [2]int32
		tile *region
		last uint64
	}
	tick uint64
}

func (c *tileCache) get(k [2]int32) *region {
	c.mu.Lock()

	c.tick++

	for i := range c.entries {
		x := &c.entries[i]
		if x.last != 0 && x.key == k {
			x.last = c.tick
			tile := x.tile
			c.mu.Unlock()
			return tile
		}
	}
	if ch := c.loading[k]; ch != nil {
		c.mu.Unlock()
		<-ch
		return c.get(k)
	}
	if c.loading == nil {
		c.loading = map[[2]int32]chan struct{}{}
	}
	ch := make(chan struct{})
	c.loading[k] = ch
	c.mu.Unlock()
	tile, err := loadTile(filepath.Join(c.dir, fmt.Sprintf("%d_%d.l2j", k[0], k[1])))
	if err != nil {
		tile = nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.loading, k)
	close(ch)
	x := &c.entries[0]
	for i := range c.entries {
		if c.entries[i].last < x.last {
			x = &c.entries[i]
		}
	}
	c.tick++
	x.key, x.last = k, c.tick
	x.tile = tile
	return tile
}
