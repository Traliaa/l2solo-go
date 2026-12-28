package interlude

import (
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestMonsterWalkHome(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	home := point{x: regionX + 8, y: regionY + 8}
	now := time.Now()
	for _, tc := range []struct {
		name           string
		offset         int32
		blocked, other bool
	}{
		{"boundary", 300, false, false}, {"outside", 301, false, false}, {"other enemy", 400, false, true}, {"blocked", 400, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &npcData{Type: "Monster", Level: 1}
			d.Stats.Walk.Speed = 40
			d.Stats.Run.Speed = 120
			n := &npc{point: home, data: d, hp: 50, maxHP: 60, id: 5}
			from := home
			from.x += tc.offset
			terrain := geo
			if tc.blocked {
				block := []byte{1}
				for range 64 {
					block = cell(block, 0, 0)
				}
				var e error
				terrain, e = parseRegion(append(block, flatMap(0)[3:]...))
				if e != nil {
					t.Fatal(e)
				}
			}
			n.moved.Store(&from)
			lost := &participant{id: 1}
			n.victim = lost
			n.hate = map[*participant]int64{lost: 5}
			n.damage = map[*participant]int64{lost: 4}
			if tc.other {
				enemy := &participant{id: 3}
				enemy.here.Store(&presence{})
				n.hate[enemy] = 2
			}
			mods := &statMods{}
			mods.dex[0] = 1.25
			g := &Game{gamePack: gamePack{geo: terrain, mods: mods}}
			observer := func() *play { return &play{game: g, life: life{actor: &participant{id: 2}, health: 100}} }
			step := func(s *play, at time.Time) {
				if err := s.respond(n, at); err != nil {
					t.Error(err)
				}
			}
			step(observer(), now)
			if n.location() != from {
				t.Fatal("teleported")
			}
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() { step(observer(), now.Add(time.Second)) })
			}
			wg.Wait()
			if tc.offset <= 300 || tc.blocked || tc.other {
				if n.location() != from || n.homePath != nil {
					t.Fatal("unexpected movement")
				}
				return
			}
			want := from
			want.x -= 50
			if n.location() != want || n.hp != 50 || n.victim != nil || len(n.hate) != 0 || len(n.damage) != 0 {
				t.Fatal("first step", n.location(), want)
			}
			step(observer(), now.Add(8*time.Second))
			if n.location() != home || n.moved.Load() != nil {
				t.Fatal("stopped short of home")
			}
		})
	}
}

func TestMonsterHomePack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires CT0 geodata and monster definitions")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range p.mobiles {
		if n.data.ID != 20120 {
			continue
		}
		from := n.point
		from.x += 520
		surface, ok := p.geo.nearest(from)
		if !ok {
			continue
		}
		from.z = surface.z
		policy := geoPolicy{avoidObstructed: true, pathfinding: true}
		if !p.geo.canMoveToTarget(from, n.point, policy) || !p.geo.canMoveToTarget(n.point, from, policy) {
			continue
		}
		fighter := testFighter(p, 0, n)
		now := time.Now()
		if err := fighter.land(n, now, 1); err != nil {
			t.Fatal(err)
		}
		fighter.selected.PosX, fighter.selected.PosY, fighter.selected.PosZ = from.x, from.y, from.z
		for range 100 {
			if err := fighter.respond(n, now); err != nil {
				t.Fatal(err)
			}
			now = now.Add(100 * time.Millisecond)
			if distance2(n.location(), n.point) >= 400 {
				break
			}
		}
		from = n.location()
		if distance2(from, n.point) < 400 {
			t.Fatal("wolf did not chase")
		}
		fighter.leave()
		watcher := testFighter(p, 0, n)
		defer watcher.leave()
		for i := range 301 {
			if err := watcher.respond(n, now.Add(time.Duration(i)*100*time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if i == 10 && (n.location() == from || n.location() == n.point) {
				t.Fatal("expected walk")
			}
			if i == 11 {
				if err := watcher.land(n, now.Add(1100*time.Millisecond), 1); err != nil {
					t.Fatal(err)
				}
				before := n.location()
				if err := watcher.respond(n, now.Add(1150*time.Millisecond)); err != nil {
					t.Fatal(err)
				}
				if n.location() != before {
					t.Fatal("stale movement after new damage")
				}
				watcher.leave()
				watcher = testFighter(p, 0, n)
				defer watcher.leave()
			}
		}
		if n.location() != n.point {
			t.Fatal("wolf did not reach spawn")
		}
		return
	}
	t.Fatal("no walkable wolf spawn")
}

func TestMonsterHomeDetour(t *testing.T) {
	r := wallTerrain(t)
	from := point{regionX + 24, regionY + 56, -4000}
	for _, tc := range []struct {
		name   string
		offset int32
		attack bool
	}{
		{"boundary", 300, false}, {"walk", 301, false}, {"interrupt", 301, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := from
			home.x += tc.offset
			if r.canMoveToTarget(from, home, geoPolicy{}) {
				t.Fatal("missing wall")
			}
			d := &npcData{Type: "Monster", Level: 1}
			d.Stats.Walk.Speed = 40
			d.Stats.Run.Speed = 120
			n := &npc{point: home, data: d, hp: 50, maxHP: 50, id: 7}
			n.moved.Store(&from)
			lost := &participant{id: 1}
			n.hate = map[*participant]int64{lost: 5}
			n.damage = map[*participant]int64{lost: 4}
			mods := &statMods{}
			mods.dex[0] = 1.25
			s := &play{game: &Game{gamePack: gamePack{geo: r, mods: mods}}, life: life{actor: &participant{id: 2}, health: 100}}
			s.actor.here.Store(&presence{point: home})
			now := time.Now()
			step := func(i int) {
				t.Helper()
				if err := s.respond(n, now.Add(time.Duration(i)*20*time.Millisecond)); err != nil {
					t.Fatal(err)
				}
			}
			step(0)
			if tc.offset == 300 {
				step(500)
				if n.location() != from || n.homePath != nil {
					t.Fatal("started inside drift range")
				}
				return
			}
			route := n.homePath
			if len(route) <= int(tc.offset)+1 || route[0] != from || route[len(route)-1] != home {
				t.Fatalf("missing detour: %d points", len(route))
			}
			if len(n.homeLegs) < 2 {
				t.Fatal("missing turns")
			}
			expected := make([]int32, 0, len(route))
			start := 0
			for _, leg := range n.homeLegs {
				end := start + leg.steps
				angle := combatHeading(route[start], route[end])
				for range leg.steps {
					expected = append(expected, angle)
				}
				start = end
			}
			expected = append(expected, expected[len(expected)-1])
			if len(expected) != len(route) {
				t.Fatal("route lengths")
			}
			prev := from
			for i := 1; i < len(route); i++ {
				step(i)
				pos, heading := n.pose()
				if heading != expected[i] {
					t.Fatalf("step %d heading %d want %d", i, heading, expected[i])
				}
				if pos != route[i] || !r.canMoveToTarget(prev, pos, geoPolicy{}) {
					t.Fatalf("step %d: %v to %v, want %v", i, prev, pos, route[i])
				}
				if tc.attack && i == 20 {
					if err := s.land(n, now.Add(400*time.Millisecond), 1); err != nil {
						t.Fatal(err)
					}
					if n.homePath != nil || n.homeLegs != nil || !n.step.IsZero() || n.travel != 0 || n.hate[s.actor] == 0 {
						t.Fatal("stale detour")
					}
					return
				}
				prev = pos
			}
			if n.location() != home || n.moved.Load() != nil || n.homePath != nil {
				t.Fatal("not at spawn")
			}
		})
	}
}

func TestMonsterHomeNoExit(t *testing.T) {
	// Trap the monster in its starting cell, with an open destination.
	block := []byte{1}
	for i := range 64 {
		mask := byte(15)
		if i == 0 {
			mask = 0
		}
		block = cell(block, 0, mask)
	}
	r, err := parseRegion(append(block, flatMap(0)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	from := point{regionX + 8, regionY + 8, 0}
	home := point{from.x + 400, from.y, 0}
	if r.canMoveToTarget(from, home, geoPolicy{}) || len(r.findPath(from, home, false)) != 0 {
		t.Fatal("expected isolated cell")
	}
	if path, _ := r.monsterHomePath(from, home); path != nil {
		t.Fatal("route through a closed cell")
	}
}

func returnTerrain(t *testing.T) *region {
	t.Helper()
	open := func(x, y int) bool { return (x != 1 || y != 3) && (x != 15 || y >= 15) }
	raw := flatMap(0)
	// Replace flat blocks from high to low, including both sides of the wall.
	for _, block := range []int{513, 512, 257, 256, 0} {
		b := []byte{1}
		for i := range 64 {
			x, y := block/256*8+i/8, block%256*8+i%8
			mask := byte(0)
			for j, delta := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if open(x, y) && open(x+delta[0], y+delta[1]) {
					mask |= 1 << j
				}
			}
			b = cell(b, 0, mask)
		}
		raw = slices.Replace(raw, block*3, block*3+3, b...)
	}
	r, err := parseRegion(raw)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Place the spawn in an isolated cell. A second wall forces a turn on
// the way to the closest CT0 search-grid point outside the enclosure.
func TestMonsterNearestReturn(t *testing.T) {
	home := point{regionX + 24, regionY + 56, 0}
	from := point{home.x + 400, home.y, 0}
	// With a 400-unit margin, the grid starts at home - (400,400).
	want := point{home.x + 100, home.y + 100, 0}
	r := returnTerrain(t)
	if len(r.findPath(from, home, false)) != 0 || len(r.findPath(from, want, false)) < 2 {
		t.Fatal("expected blocked spawn and reachable alternative")
	}
	for _, interrupt := range []bool{false, true} {
		d := &npcData{Type: "Monster", Level: 1}
		d.Stats.Walk.Speed = 40
		n := &npc{point: home, data: d, hp: 50, maxHP: 50, id: 7}
		n.moved.Store(&from)
		lost := &participant{id: 1}
		n.hate = map[*participant]int64{lost: 5}
		n.damage = map[*participant]int64{lost: 4}
		s := &play{game: &Game{gamePack: gamePack{geo: r}}, life: life{actor: &participant{id: 2}, health: 100}}
		s.actor.here.Store(&presence{point: from})
		now := time.Now()
		step := func(after time.Duration) {
			t.Helper()
			if err := s.respond(n, now.Add(after)); err != nil {
				t.Fatal(err)
			}
		}
		step(0)
		if len(n.homePath) <= 40 || n.homePath[len(n.homePath)-1] != want || n.location() != from {
			t.Fatal("wrong fallback route", len(n.homePath))
		}
		first := n.homePath[40]
		step(time.Second)
		if n.location() != first {
			t.Fatal("unexpected speed")
		}
		if interrupt {
			if err := s.land(n, now.Add(time.Second), 1); err != nil {
				t.Fatal(err)
			}
			if n.homePath != nil || n.hate[s.actor] == 0 || n.location() != first {
				t.Fatal("attack did not cancel fallback")
			}
			continue
		}
		step(30 * time.Second)
		step(time.Minute)
		if n.location() != want || n.homePath != nil || n.point != home {
			t.Fatal("jump to unreachable spawn", n.location())
		}
	}
}
