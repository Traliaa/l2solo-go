// Fixed CT0 quest 404 locations. Height policy follows Living Worlds Spawn.java
// and GeoEngine.getHeight. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func quest404Spawn(id int32) bool {
	return id == 20021 || id == 20359 || id == 27030 || id >= 30409 && id <= 30413
}

func quest404Type(d *npcData) bool {
	if d.ID >= 30409 {
		return d.Type == "Folk"
	}
	return d.Type == "Monster"
}

type spawnZone struct {
	territory
	Shape string
}

type spawnWater = spawnZone

func loadSpawnWater(dir string) ([]spawnWater, error) {
	return loadSpawnZones(dir, "WaterZone", "water.xml", "custom_water.xml")
}

func loadSpawnZones(dir, kind string, files ...string) ([]spawnZone, error) {
	var zones []spawnZone
	for _, name := range files {
		var doc struct {
			Enabled bool `xml:"enabled,attr"`
			Zones   []struct {
				Shape string `xml:"shape,attr"`
				Type  string `xml:"type,attr"`
				Min   *int32 `xml:"minZ,attr"`
				Max   *int32 `xml:"maxZ,attr"`
				Nodes []struct {
					X *int32 `xml:"X,attr"`
					Y *int32 `xml:"Y,attr"`
				} `xml:"node"`
			} `xml:"zone"`
		}
		err := readDataXML(filepath.Join(dir, "zones", name), &doc)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !doc.Enabled {
			continue
		}
		for _, raw := range doc.Zones {
			if raw.Type != kind {
				continue
			}
			if raw.Min == nil || raw.Max == nil {
				return nil, fmt.Errorf("missing zone bounds in %s", name)
			}
			z := spawnZone{Shape: raw.Shape, territory: territory{Min: *raw.Min, Max: *raw.Max}}
			for _, node := range raw.Nodes {
				if node.X == nil || node.Y == nil {
					return nil, fmt.Errorf("missing zone coordinate in %s", name)
				}
				z.Nodes = append(z.Nodes, xy{*node.X, *node.Y})
			}
			if z.Shape == "Cuboid" && z.Max < z.Min {
				z.Min, z.Max = z.Max, z.Min
			}
			validShape := z.Shape == "Cuboid" && len(z.Nodes) == 2 || z.Shape == "NPoly" && len(z.Nodes) >= 3
			if z.Max < z.Min || !validShape {
				return nil, fmt.Errorf("invalid spawn zone in %s", name)
			}
			zones = append(zones, z)
		}
	}
	return zones, nil
}

func (z spawnZone) covers(p point) bool {
	if p.z < z.Min || p.z > z.Max {
		return false
	}
	if z.Shape == "NPoly" {
		return z.contains(p.x, p.y)
	}
	a, b := z.Nodes[0], z.Nodes[1]
	return p.x >= min(a.X, b.X) && p.x < max(a.X, b.X) && p.y >= min(a.Y, b.Y) && p.y < max(a.Y, b.Y)
}

func (n *npc) place404(g *region, water []spawnWater) bool {
	h, ok := g.nearest(n.point)
	if !ok || h.mask == 0 {
		return false
	}
	// Legacy imports omit water zones. Keep their exact XML coordinates.
	if !n.monster() || len(water) == 0 || absDelta(h.z, n.z) >= 300 {
		return true
	}
	for _, z := range water {
		if z.covers(n.point) {
			return true
		}
	}
	n.z = h.z
	return true
}
