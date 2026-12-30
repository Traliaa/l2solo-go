package interlude

import (
	"cmp"
	"slices"
	"time"
)

// WorldCell is an anonymous 2048 by 2048 sector, combined across elevations.
type WorldCell struct {
	X       int32 `json:"x"`
	Y       int32 `json:"y"`
	Players int   `json:"players"`
	Bots    int   `json:"bots,omitempty"`
	NPCs    int   `json:"npcs"`
	Alive   int   `json:"alive"`
	Dead    int   `json:"dead"`
}

type WorldSnapshot struct {
	AnimationOverruns uint64      `json:"animationOverruns,omitempty"`
	At                time.Time   `json:"at"`
	Server            int32       `json:"server"`
	Minutes           int32       `json:"minutes"`
	Online            int         `json:"online"`
	Bots              int         `json:"bots"`
	Regions           int         `json:"regions"`
	Ground            int         `json:"ground"`
	Rates             [4]float64  `json:"rates"`
	Cells             []WorldCell `json:"cells"`
}

func (g *Game) Observe() WorldSnapshot {
	now := time.Now().UTC()
	rates := g.rates.current()
	out := WorldSnapshot{At: now, Server: g.server.ID, Minutes: gameMinutes(g.reference, now), Regions: g.report.Regions, Rates: [4]float64{rates.xp, rates.sp, rates.adena, rates.drop}, Cells: []WorldCell{}}
	out.AnimationOverruns = g.animations.dropped.Load()
	counts := map[point]*WorldCell{}
	cell := func(p point) *WorldCell {
		k := cellID(p)
		k.z = 0
		if counts[k] == nil {
			counts[k] = &WorldCell{X: k.x, Y: k.y}
		}
		return counts[k]
	}
	g.mu.Lock()
	for a := range g.chat {
		if a.mapBot {
			out.Bots++
		} else {
			out.Online++
		}
		if pos := a.here.Load(); pos != nil {
			if a.mapBot {
				cell(pos.point).Bots++
			} else {
				cell(pos.point).Players++
			}
		}
	}
	g.mu.Unlock()
	// The spawn index is immutable after load. Read the current position of each mobile.
	for _, group := range g.npcs {
		for _, n := range group {
			if !n.inPeriod(out.Minutes < 360) {
				continue
			}
			c := cell(n.location())
			if !n.monster() {
				c.NPCs++
				continue
			}
			n.mu.Lock()
			alive := n.hp > 0
			n.mu.Unlock()
			if alive {
				c.Alive++
			} else {
				c.Dead++
			}
		}
	}
	g.ground.Lock()
	for _, item := range g.ground.items {
		if !item.claimed && now.Sub(item.at) < item.duration {
			out.Ground++
		}
	}
	g.ground.Unlock()
	for _, c := range counts {
		out.Cells = append(out.Cells, *c)
	}
	slices.SortFunc(out.Cells, func(a, b WorldCell) int { return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X)) })
	return out
}

// Presence contains only world-local IDs, never login names or session data.
type Presence struct {
	Server int32     `json:"server"`
	At     time.Time `json:"at"`
	IDs    []int32   `json:"ids"`
}

func (g *Game) Presence() Presence {
	g.mu.Lock()
	defer g.mu.Unlock()
	p := Presence{Server: g.server.ID, At: time.Now().UTC(), IDs: make([]int32, 0, len(g.chat))}
	for a := range g.chat {
		if a.here.Load() != nil {
			p.IDs = append(p.IDs, a.id)
		}
	}
	return p
}
