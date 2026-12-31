// CT0 RequestRestartPoint (town), MapRegionData, RespawnZone and
// Creature.teleToLocation for ordinary players without karma. See NOTICE.
package interlude

import (
	"math/rand/v2"
	"path/filepath"
	"time"
)

type restartZone struct {
	territory
	Races []struct {
		Name  string `xml:"name,attr"`
		Point string `xml:"point,attr"`
	} `xml:"race"`
}
type restartMap struct {
	bbs   map[string]int32
	towns map[string][]point
	grid  map[xy]string
	bans  map[string]map[string]string
	zones []restartZone
}

func (m *restartMap) load(root string) error {
	files, err := definitionGlob(filepath.Join(root, "data", "mapregion", "*.xml"))
	if err != nil || len(files) == 0 {
		return err
	}
	m.towns = map[string][]point{}
	m.bbs = map[string]int32{}
	m.grid = map[xy]string{}
	m.bans = map[string]map[string]string{}
	for _, f := range files {
		var doc struct {
			Enabled bool `xml:"enabled,attr"`
			Regions []struct {
				BBS  int32  `xml:"bbs,attr"`
				Name string `xml:"name,attr"`
				// MapRegionData uses uppercase coordinates, unlike territory nodes.
				Maps []struct {
					X int32 `xml:"X,attr"`
					Y int32 `xml:"Y,attr"`
				} `xml:"map"`
				Spawn []struct {
					X       int32 `xml:"X,attr"`
					Y       int32 `xml:"Y,attr"`
					Z       int32 `xml:"Z,attr"`
					Chaotic bool  `xml:"isChaotic,attr"`
				} `xml:"respawnPoint"`
				Banned []struct {
					Race  string `xml:"race,attr"`
					Point string `xml:"point,attr"`
				} `xml:"banned"`
			} `xml:"region"`
		}
		if err := readDataXML(f, &doc); err != nil {
			return err
		}
		if !doc.Enabled {
			continue
		}
		for _, r := range doc.Regions {
			m.bbs[r.Name] = r.BBS
			for _, k := range r.Maps {
				m.grid[xy{k.X, k.Y}] = r.Name
			}
			for _, p := range r.Spawn {
				if !p.Chaotic {
					m.towns[r.Name] = append(m.towns[r.Name], point{p.X, p.Y, p.Z})
				}
			}
			m.bans[r.Name] = map[string]string{}
			for _, b := range r.Banned {
				m.bans[r.Name][b.Race] = b.Point
			}
		}
	}
	var list struct {
		Zones []restartZone `xml:"zone"`
	}
	if err := readDataXML(filepath.Join(root, "data", "zones", "respawn.xml"), &list); err != nil {
		return err
	}
	m.zones = list.Zones
	return nil
}
func (m *restartMap) town(p point, race int32) []point {
	town := m.townName(p, race)
	if len(m.towns[town]) == 0 {
		town = "talking_island_town"
	}
	return m.towns[town]
}

// Item casts need to distinguish a missing destination from the emergency
// fallback used to revive a dead player.
func (m *restartMap) townName(p point, race int32) string {
	name := [...]string{"HUMAN", "ELF", "DARK_ELF", "ORC", "DWARF"}[race]
	town := m.grid[xy{(p.x >> 15) + 20, (p.y >> 15) + 18}]
	for _, z := range m.zones {
		if p.z < z.Min || p.z > z.Max || !z.contains(p.x, p.y) {
			continue
		}
		for _, r := range z.Races {
			if r.Name == name {
				town = r.Point
				break
			}
		}
		break
	}
	if alt := m.bans[town][name]; alt != "" {
		town = alt
	}
	return town
}
func (s *play) restoreLife(hp float64, level int32) {
	s.reviveOffer = false
	s.partyOffer = nil
	s.actor.raise.Store(nil)
	s.preservedOnDeath = false
	s.health = hp
	s.regen = time.Time{}
	s.actor.here.Store(&presence{position(s.selected), level})
}
func (s *play) restartTown(b []byte) error {
	if len(b) != 5 || s.health > 0 || le.Uint32(b[1:]) != 0 && le.Uint32(b[1:]) != 3 {
		return s.send(packet{37})
	}
	c, t := s.selected, s.base()
	options := s.game.restart.town(position(c), t.race)
	if le.Uint32(b[1:]) == 3 {
		if err := s.syncCastle(s.commandTime()); err != nil {
			return err
		}
		h, ok := s.hqSpawn()
		if !ok {
			return s.send(packet{37})
		}
		options = []point{h}
	}
	if len(options) == 0 || s.game.geo == nil {
		return s.send(packet{37})
	}
	origin := options[rand.IntN(len(options))]
	var at point
	policy := geoPolicy{avoidObstructed: true, pathfinding: true}
	for range 101 {
		at = point{origin.x + rand.Int32N(101) - 50, origin.y + rand.Int32N(101) - 50, origin.z}
		if distance3(origin, at) >= min(50, 2*t.radius[c.Sex]) && s.game.geo.canMoveToTarget(origin, at, policy) {
			break
		}
	}
	at = s.game.geo.getValidLocation(origin, at, policy)
	if _, ok := s.game.geo.nearest(at); !ok {
		return s.send(packet{37})
	}
	at.z += 5
	c.PosX, c.PosY, c.PosZ, c.Heading = at.x, at.y, at.z, 0
	s.move = motion{dirty: true}
	s.target = 0
	s.restoreLife(t.hp*0.65, t.level)
	return s.send(s.teleportPacket(c.ObjectID, at), packet{7}.ints(c.ObjectID), s.info())
}
