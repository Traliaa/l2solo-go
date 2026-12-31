package interlude

import (
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"
)

// CT0 TownPets and WalkingManager. Match routes against authored coordinates,
// before any small correction to the visible spawn floor.
type townStart struct {
	id int32
	at point
}
type townStop struct {
	X     int32 `xml:"X,attr"`
	Y     int32 `xml:"Y,attr"`
	Z     int32 `xml:"Z,attr"`
	Delay int   `xml:"delay,attr"`
	Run   bool  `xml:"run,attr"`
}
type townRoutes map[townStart][]townStop

func loadTownRoutes(dir string) (townRoutes, error) {
	var doc struct {
		Routes []struct {
			Name    string `xml:"name,attr"`
			Repeat  bool   `xml:"repeat,attr"`
			Style   string `xml:"repeatStyle,attr"`
			Targets []struct {
				ID int32 `xml:"id,attr"`
				X  int32 `xml:"spawnX,attr"`
				Y  int32 `xml:"spawnY,attr"`
				Z  int32 `xml:"spawnZ,attr"`
			} `xml:"target"`
			Stops []townStop `xml:"point"`
		} `xml:"route"`
	}
	if err := readDataXML(filepath.Join(dir, "Routes.xml"), &doc); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	routes := townRoutes{}
	for _, r := range doc.Routes {
		if r.Name != "running_boy" {
			continue
		}
		if !r.Repeat || r.Style != "back" || len(r.Stops) < 2 {
			return nil, errors.New("invalid running_boy route")
		}
		for _, p := range r.Stops {
			if !p.Run || p.Delay < 0 {
				return nil, errors.New("invalid running_boy stop")
			}
		}
		for _, t := range r.Targets {
			routes[townStart{t.ID, point{t.X, t.Y, t.Z}}] = r.Stops
		}
	}
	return routes, nil
}

type townWalk struct {
	stops      []townStop
	index, dir int
	next, last time.Time
	path       []point
}

func (r townRoutes) walker(id int32, at point) *townWalk {
	switch id {
	case 31202, 31203, 31204, 31205, 31206, 31207, 31208, 31209, 31266, 31593, 31606, 31609, 31625, 31630, 31703, 31704, 31758, 31955:
		return &townWalk{}
	}
	if stops := r[townStart{id, at}]; len(stops) >= 2 {
		return &townWalk{stops: stops, dir: 1}
	}
	return nil
}
func (w *townWalk) arrived(now time.Time) {
	w.next = now.Add(time.Duration(w.stops[w.index].Delay)*time.Second + 100*time.Millisecond)
	if w.index+w.dir < 0 || w.index+w.dir >= len(w.stops) {
		w.dir = -w.dir
	}
	w.index += w.dir
}

// Nearby sessions drive one shared clock under npc.mu. Never catch up a
// long idle interval by jumping across cells when a player returns.
func (n *npc) stepTown(g *region, now time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	w := n.walkTown
	pet := len(w.stops) == 0
	if w.last.IsZero() {
		w.last = now
		if pet {
			w.next = now.Add(5 * time.Second)
		}
		return
	}
	elapsed := now.Sub(w.last)
	if elapsed < 250*time.Millisecond {
		return
	}
	w.last = now
	from := n.location()
	if !now.Before(w.next) && len(w.path) == 0 {
		var to point
		if pet {
			w.next = now.Add(5 * time.Second)
			to = g.getValidLocation(from, point{n.point.x + rand.Int32N(101) - 50, n.point.y + rand.Int32N(101) - 50, from.z}, geoPolicy{pathfinding: true})
			if distance3(from, to) <= 20 || absDelta(from.z, to.z) > maxStep {
				return
			}
		} else {
			p := w.stops[w.index]
			to = point{p.X, p.Y, p.Z}
			if from.x == to.x && from.y == to.y {
				w.arrived(now)
				return
			}
			var ok bool
			to, ok = g.trace(from, to, geoPolicy{pathfinding: true}, true)
			if !ok || distance3(from, to) > 3000 {
				w.next = now.Add(time.Second)
				return
			}
		}
		w.path = g.segment(from, to)
	}
	if len(w.path) == 0 {
		return
	}
	step := min(len(w.path)-1, max(1, int(float64(n.data.Stats.Run.Speed)*min(elapsed, time.Second).Seconds())))
	at := w.path[step]
	n.face(from, at)
	n.moved.Store(&at)
	w.path = w.path[step:]
	if len(w.path) == 1 {
		w.path = nil
		if !pet {
			w.arrived(now)
		}
	}
}
