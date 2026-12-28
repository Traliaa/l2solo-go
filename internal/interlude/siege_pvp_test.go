//go:build siegepreview

package interlude

import (
	p "l2solo/internal/bots/population"
	sp "l2solo/internal/siegepreview"
	"slices"
	"testing"
	"time"
)

type pvpTerrain struct {
	base   sp.Terrain
	off    bool
	caches []*siegeRays
}

func (t *pvpTerrain) Bind(m sp.CastleMap, b *p.SiegeBattle) sp.Surface {
	g := t.base.Bind(m, b).(siegeTerrain)
	if t.off {
		g.rays = nil
	} else {
		t.caches = append(t.caches, g.rays)
	}
	return g
}

func TestSightCacheCT0(t *testing.T) {
	layout, b, tr := gludioMap(t)
	g := tr.Bind(layout, &b).(siegeTerrain)
	r := b.Approaches[0]
	for id, d := range b.Doors {
		d.Open = true
		b.Doors[id] = d
	}
	if !g.Visible(r.Outside, r.Inside) {
		t.Fatal("first open-gate ray")
	}
	if !g.Sight(r.Outside, r.Inside, 0) || g.rays.hits != 1 {
		t.Fatal("open gate", g.rays)
	}
	g.Visible(r.Inside, r.Outside)
	if g.rays.traces != 2 {
		t.Fatal("reversed trace")
	}
	d := b.Doors[r.Door]
	d.Open = false
	b.Doors[r.Door] = d
	if g.Visible(r.Outside, r.Inside) {
		t.Fatal("cached through closed gate")
	}
	if !g.Sight(r.Outside, r.Inside, r.Door) {
		t.Fatal("door exception")
	}
	if tr.Bind(layout, &b).(siegeTerrain).rays == g.rays {
		t.Fatal("shared between ticks")
	}
}

func TestDensePvPCT0(t *testing.T) {
	layout, battle, tr := gludioMap(t)
	g := tr.Bind(layout, &battle)
	var starts []sp.Point
	origin := sp.Point{X: -18464, Y: 113470, Z: -2768}
	for i := range 40 {
		for j := range 40 {
			a := origin
			a.X += float64(i * 6)
			a.Y -= float64(j * 6)
			if q, ok := g.Floor(origin, a); ok && g.Visible(origin, q) {
				starts = append(starts, q)
			}
		}
	}
	if len(starts) < 1000 {
		t.Fatal("insufficient CT0 positions", len(starts))
	}
	for _, n := range []int{500, 1000} {
		var baseline []sp.CombatEvent
		for _, off := range []bool{true, false} {
			w, _ := gludioFixture(t, 1)
			w.Squads = map[int64]*sp.Squad{}
			w.Guards = nil
			for i := range n / 10 {
				clan := int64(i + 100)
				leader := clan * 100
				s := &sp.Squad{Clan: p.SiegeClan{ID: clan, Leader: leader, Level: 4, Autonomous: true}, Units: map[int64]*sp.Fighter{}}
				order := p.SiegeOrder{Castle: 1, Start: 1, End: w.Battle.End, Leader: leader, Clan: clan}
				for j := range 10 {
					id := leader + int64(j)
					s.Clan.Members = append(s.Clan.Members, p.SiegeMember{ID: id, Bot: true, Level: 78})
					if j%5 == 0 {
						order.Parties = append(order.Parties, nil)
					}
					order.Parties[j/5] = append(order.Parties[j/5], id)
					pos := starts[((i*10+j)*137)%n]
					u := &sp.Fighter{Actor: p.AssaultActor{Position: pos, Alive: true, OnField: true}, Attack: 550, Reach: 600, Speed: 120, Cooldown: 1000, Vitals: sp.Vitals{MaxHP: 100000, HP: 100000, Defence: 500}}
					if j%5 == 0 {
						u.Casting = &sp.SpellCast{Due: 1001, Target: id, Takeover: w.Battle.Takeover, Skill: sp.Skill{ID: 1040, Kind: "buff", Effect: "shield", Factor: 1.1, Duration: 60000, Radius: 600, Aura: true}}
					}
					s.Units[id] = u
				}
				w.Squads[clan] = s
				w.Battle.Orders[clan] = order
				w.Battle.Registrations[clan] = "attacker"
			}
			terrain := &pvpTerrain{base: tr, off: off}
			var events []sp.CombatEvent
			start := time.Now()
			for i := range 3 {
				r, err := w.Step(0, int64(1001+i*1000), terrain)
				if err != nil {
					t.Fatal(err)
				}
				events = append(events, r.Combat...)
			}
			elapsed := time.Since(start)
			buffs, hits, traces := 0, 0, 0
			for _, ev := range events {
				if ev.Action == "buff" {
					buffs++
				}
			}
			for _, cache := range terrain.caches {
				hits += cache.hits
				traces += cache.traces
			}
			t.Logf("bots=%d cache=%v elapsed=%s events=%d buffs=%d hits=%d traces=%d", n, !off, elapsed, len(events), buffs, hits, traces)
			if buffs < n/2 || len(events)-buffs < 2*n {
				t.Fatal("insufficient combat")
			}
			if off {
				baseline = events
			} else if hits == 0 || !slices.Equal(events, baseline) {
				t.Fatal("cache mismatch")
			}
		}
	}
}
