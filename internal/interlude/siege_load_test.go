//go:build siegepreview

package interlude

import (
	"context"
	p "l2solo/internal/bots/population"
	sp "l2solo/internal/siegepreview"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestAsyncGateSnapshot(t *testing.T) {
	pool := sp.NewRoutePool(1, 1)
	defer pool.Close()
	g := siegeTerrain{pool: pool}
	m := sp.CastleMap{Gates: []sp.Barrier{{ID: 1, X: 42}}}
	b := &p.SiegeBattle{Doors: map[int64]p.SiegeStructure{}}
	closed := g.Bind(m, b).(asyncSurface)
	b.Doors[1] = p.SiegeStructure{Open: true}
	m.Gates[0].X = 100
	opened := g.Bind(m, b).(asyncSurface)
	if opened.geometry == closed.geometry || len(opened.frozen.layout.Gates) != 0 || closed.frozen.layout.Gates[0].X != 42 || closed.frozen.battle.Doors[1].Open {
		t.Fatal("worker sees mutable gates")
	}
}

// Exercise the shared scheduler separately from the world tick. The
// repeated requests model actors polling the same legs during a burst.
func TestMixedRoutesCT0(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	tr, pool, err := OpenAsyncRegionalTerrain(os.DirFS(root), filepath.Join(root, "Geodata"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	g := tr.Bind(sp.CastleMap{}, nil).(asyncSurface)
	origin := sp.Point{X: 131176, Y: 114676, Z: -3720}
	goal := sp.Point{X: 154695, Y: 121097, Z: -3752}
	var starts []sp.Point
	for i := -6; i <= 6; i++ {
		for j := -6; j <= 6; j++ {
			a := origin
			a.X += float64(i * 12)
			a.Y += float64(j * 12)
			if q, ok := g.Floor(origin, a); ok && q != origin && g.Straight(q, origin) {
				starts = append(starts, q)
			}
		}
	}
	if len(starts) < 96 {
		t.Fatal(len(starts))
	}
	poll := func(i int) ([]sp.Point, sp.RouteState) {
		if i >= 96 {
			return g.PollCombat(starts[i-96], goal)
		}
		priority := sp.MarchRoute
		if i%2 == 0 {
			priority = sp.TownRoute
		}
		return g.PollRoute(starts[i], origin, 32, priority)
	}
	start := time.Now()
	for i := range 10000 {
		if _, state := poll(i % 112); state == sp.RouteBusy || state == sp.RouteClosed {
			t.Fatal(i, state)
		}
	}
	elapsed := time.Since(start)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := pool.WaitIdle(ctx); err != nil {
		t.Fatal(err)
	}
	for i := range 112 {
		path, state := poll(i)
		if state != sp.RouteReady || len(path) == 0 {
			t.Fatal(i, state, path)
		}
		if i >= 96 {
			if _, ok := g.Floor(starts[i-96], path[0]); !ok {
				t.Fatal("invalid combat step", i)
			}
		}
	}
	s := pool.Stats()
	if s.Completed != 112 || s.Combat != 16 || s.Submitted != 112 || s.Queued != 0 {
		t.Fatal(s)
	}
	t.Logf("polls=10000 polling=%s total=%s pool=%+v", elapsed, time.Since(start), s)
}

func BenchmarkCT0QuestRoute(b *testing.B) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		b.Skip("requires CT0")
	}
	tr, err := OpenRegionalTerrain(os.DirFS(root), filepath.Join(root, "Geodata"))
	if err != nil {
		b.Fatal(err)
	}
	g := tr.Bind(sp.CastleMap{}, nil).(siegeTerrain)
	for _, tc := range []struct {
		name string
		a, b point
	}{
		{"Tower", point{113773, 17303, 2952}, point{118600, 16724, 5984}},
		{"Valley", point{131176, 114676, -3728}, point{154695, 121097, -3752}},
		{"Forge", point{183813, -115157, -3303}, point{191296, -115472, -1584}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			a, z := siegeCoords(tc.a), siegeCoords(tc.b)
			g.locate(a)
			g.locate(z)
			b.ReportAllocs()
			for b.Loop() {
				path := g.QuestRoute(a, z, 120)
				if len(path) == 0 {
					b.Fatal("no path")
				}
			}
		})
	}
}

// Fixed rosters isolate the cost of a combined world tick, including
// actor admission, geodata, orders and movement, from raid recruitment.
func TestMassMarchCT0(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	tr, err := OpenRegionalTerrain(os.DirFS(root), filepath.Join(root, "Geodata"))
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		count, regions int
		async          bool
	}{{300, 1, false}, {1000, 1, false}, {3000, 1, false}, {3000, 3, false}, {3000, 3, true}, {5000, 3, true}, {10000, 3, true}} {
		var pool *sp.RoutePool
		if scenario.async {
			tr, pool, err = OpenAsyncRegionalTerrain(os.DirFS(root), filepath.Join(root, "Geodata"), 0)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
		}
		count := scenario.count
		w, _ := fieldGludio(t, 1)
		w.Guards = nil
		w.Squads = map[int64]*sp.Squad{}
		w.Raids = map[int64]*sp.RaidPlan{}
		g := tr.Bind(w.Layout, &w.Battle)
		type destination struct {
			boss, pass int
			origin     sp.Point
			starts     []sp.Point
		}
		destinations := []destination{
			{12211, 3865, sp.Point{X: 131176, Y: 114676, Z: -3720}, nil},
			{12372, 4295, sp.Point{X: 113773, Y: 17303, Z: 2952}, nil},
			{12899, 7267, sp.Point{X: 146396, Y: -58696, Z: -2968}, nil},
		}[:scenario.regions]
		locations := 0
		for k := range destinations {
			origin := destinations[k].origin
			starts := []sp.Point{origin}
			stride := 12
			if k > 0 {
				stride = 4
			}
			for i := -6; i <= 6; i++ {
				for j := -6; j <= 6; j++ {
					if i == 0 && j == 0 {
						continue
					}
					pos := origin
					pos.X += float64(i * stride)
					pos.Y += float64(j * stride)
					if q, ok := g.Floor(origin, pos); ok && g.Straight(q, origin) {
						starts = append(starts, q)
					}
				}
			}
			if len(starts) < 32 {
				t.Fatal("too few distinct origins", k, len(starts))
			}
			destinations[k].starts = starts
			locations += len(starts)
		}
		for i := range count / 20 {
			dest := destinations[i%len(destinations)]
			starts := dest.starts
			clan := int64(100 + i)
			leader := clan*100 + 1
			s := &sp.Squad{Clan: p.SiegeClan{ID: clan, Leader: leader, Autonomous: true, Level: 4}, Units: map[int64]*sp.Fighter{}}
			plan := &sp.RaidPlan{Boss: dest.boss, Stage: "gather"}
			order := p.SiegeOrder{Clan: clan, Leader: leader, Start: w.Battle.Start, End: w.Battle.End, Castle: w.Battle.Castle}
			for j := range 20 {
				id := leader + int64(j)
				plan.Members = append(plan.Members, id)
				s.Clan.Members = append(s.Clan.Members, p.SiegeMember{ID: id, Level: 78, Bot: true})
				if j%9 == 0 {
					order.Parties = append(order.Parties, nil)
				}
				order.Parties[j/9] = append(order.Parties[j/9], id)
				s.Units[id] = &sp.Fighter{Actor: p.AssaultActor{Position: starts[(20*i+j)%len(starts)], Alive: true, OnField: true}, Cooldown: 1000, Speed: float64(130 + 10*(j%4)), Vitals: sp.Vitals{HP: 5000, MaxHP: 5000, Defence: 500}, Bag: &sp.RaidBag{Items: map[int]int{dest.pass: 1}}}
			}
			w.Squads[clan] = s
			w.Raids[clan] = plan
			w.Battle.Registrations[clan] = "attacker"
			w.Battle.Orders[clan] = order
		}
		var times []time.Duration
		var first time.Duration
		var searches, shared, moves int
		began := time.Now()
		var firstMove, allMove time.Duration
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
		defer cancel()
		for tick := 0; tick < 50 && len(times) < 21; tick++ {
			start := time.Now()
			report, err := w.Step(0, int64(1001+tick*1000), tr)
			elapsed := time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
			if tick == 0 {
				first = elapsed
			}
			n := report.Navigation
			if n.Moving > 0 && firstMove == 0 {
				firstMove = time.Since(began)
			}
			if n.Moving == count && allMove == 0 {
				allMove = time.Since(began)
			} else if allMove != 0 {
				times = append(times, elapsed)
			}
			if pool != nil && n.Deferred > 0 {
				if err := pool.WaitIdle(ctx); err != nil {
					t.Fatal(err)
				}
			}
			searches += n.Searches
			shared += n.Shared
			moves += n.Moving
			if n.Failed > 0 || n.Searches > 4 {
				t.Fatal(count, tick, n)
			}
		}
		if len(times) < 21 || allMove == 0 {
			t.Fatal("march never ready", moves, searches)
		}
		if pool != nil {
			s := pool.Stats()
			t.Logf("async pool=%+v firstMove=%s allMove=%s", s, firstMove, allMove)
			if s.Peak > s.Workers || s.Completed != searches {
				t.Fatal(s)
			}
		}
		slices.Sort(times)
		t.Logf("actors=%d regions=%d starts=%d searches=%d reused=%d moves=%d first=%s median=%s p95=%s", count, scenario.regions, locations, searches, shared, moves, first, times[10], times[19])
		if searches > 4 || shared < count-4 || moves < count*20 {
			t.Fatal("insufficient shared progress")
		}
		for clan, s := range w.Squads {
			dest := destinations[int(clan-100)%len(destinations)]
			for _, u := range s.Units {
				pos := u.Actor.Position
				if math.Hypot(pos.X-dest.origin.X, pos.Y-dest.origin.Y) < 500 || u.Bag.Items[dest.pass] != 1 {
					t.Fatal("lagging or charged before gate", u.Actor.Position)
				}
			}
		}
	}
}
