//go:build localdev && botworldtest

package interlude

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
)

// Coordinated withdrawal is scripted. Target acquisition, motion, melee,
// loss of hate and walking home use the local world clock and server code.
func TestBotPursuit(t *testing.T) {
	bots, lanes := 30, 4
	if os.Getenv("TEST_BOT_PURSUIT") == "5000" {
		bots, lanes = 5000, 128
	}
	db := botWorldDB(t, "TEST_BOT_PURSUIT_DB")
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	groups := bots / 3
	g := huntFixture(t, db, groups+bots%3, false)()
	// The passive hunt fixture has no armour. Keep pursuit targets alive
	// for successive rounds while applying normal server damage rolls.
	for id, tpl := range g.classes {
		tpl.pDef = 40
		g.classes[id] = tpl
	}
	_, err := db.ExecContext(ctx, `UPDATE interlude_characters
        SET pos_y=$1::int+96*((substring(owner_name from '[0-9]+')::int-1)%$2::int)`, spawnY, lanes)
	must(err)
	g.npcs = cells{}
	for i := range lanes {
		at := point{spawnX - 400, spawnY + int32(i)*96, spawnZ}
		n := &npc{id: 900000 + int32(i), point: at, hp: 1000, maxHP: 1000, data: &npcData{Type: "Monster", Level: 1}}
		n.data.AI.Aggressive = true
		n.data.AI.AggroRange = 436
		d := &n.data.Stats
		d.Run.Speed, d.Walk.Speed = 260, 135
		d.Attack.Speed, d.Attack.Reach, d.Attack.Power = 1200, 65, 1
		g.mobiles = append(g.mobiles, n)
		k := cellID(at)
		g.npcs[k] = append(g.npcs[k], n)
	}
	w := localWorld{game: g, parties: make([]botParty, groups)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	for i := 0; i < bots%3; i++ {
		must(w.enterMember(ctx, &w.parties[i], fmt.Sprintf("localbot%ddps", groups+1+i), "dps"))
	}
	if len(w.owned) != bots || len(g.active) != bots {
		t.Fatal("sessions")
	}
	now := time.Now()
	started := now
	var samples []time.Duration
	var high uint64
	slow, hits, crossings := 0, 0, 0
	var mem runtime.MemStats
	lastHP := make([]float64, bots)
	for i, s := range w.owned {
		lastHP[i] = s.health
	}
	move := func(dest int32) {
		for _, s := range w.owned {
			p := position(s.selected)
			must(s.process(ctx, packet{1}.ints(dest, p.y, p.z, p.x, p.y, p.z, 1)))
			if len(s.move.path) == 0 {
				t.Fatal("no movement", s.user, p, dest)
			}
			s.move.start = now
		}
	}
	pulse := func() {
		t.Helper()
		now = now.Add(100 * time.Millisecond)
		begin := time.Now()
		must(w.pulse(now))
		elapsed := time.Since(begin)
		samples = append(samples, elapsed)
		if elapsed > 100*time.Millisecond {
			slow++
		}
		if len(samples)%10 == 0 {
			runtime.ReadMemStats(&mem)
			high = max(high, mem.HeapAlloc)
		}
		for i, s := range w.owned {
			if s.health <= 0 {
				t.Fatal("death", s.user)
			}
			if s.health < lastHP[i] {
				hits++
			}
			lastHP[i] = s.health
		}
		for _, n := range g.mobiles {
			k := cellID(w.sight.positions[n])
			if w.sight.positions[n] != n.location() || w.sight.mobile[k][w.sight.slots[n]] != n {
				t.Fatal("broken moving index")
			}
		}
	}
	var warm uint64
	for round := range 3 {
		if round > 0 {
			move(spawnX - 150)
			for range 120 {
				pulse()
			}
		}
		move(spawnX + 1600)
		acquired := map[*npc]*participant{}
		crossed, attacked, returning := map[*npc]bool{}, map[*npc]bool{}, map[*npc]bool{}
		for range 120 {
			pulse()
			for _, n := range g.mobiles {
				if a := botEnemy(n); a != nil {
					if a.here.Load().y != n.y {
						t.Fatal("wrong lane", n.id)
					}
					acquired[n] = a
				}
				if cellID(n.location()) != cellID(n.point) {
					crossed[n] = true
				}
				if n.victim != nil {
					attacked[n] = true
				}
				if n.homePath != nil {
					returning[n] = true
				}
			}
		}
		for _, n := range g.mobiles {
			if acquired[n] == nil || !crossed[n] || !attacked[n] || !returning[n] || n.location() != n.point || len(n.hate) != 0 || n.homePath != nil || n.victim != nil {
				t.Fatal("incomplete pursuit", round, n.id, acquired[n] != nil, crossed[n], attacked[n], returning[n], n.location(), n.point, len(n.hate))
			}
			if w.sight.positions[n] != n.point {
				t.Fatal("stale spawn")
			}
		}
		if len(w.sight.pursuing) != 0 {
			t.Fatal("retained pursuit")
		}
		crossings += len(crossed)
		runtime.GC()
		runtime.ReadMemStats(&mem)
		if round == 0 {
			warm = mem.HeapAlloc
		}
		if mem.HeapAlloc > warm+(8<<20) || db.Stats().InUse != 0 {
			t.Fatal("retained resources")
		}
		t.Logf("round=%d acquired=%d attacked=%d returned=%d hits=%d heap=%d workers=%d", round+1, len(acquired), len(attacked), len(returning), hits, mem.HeapAlloc, runtime.NumGoroutine())
	}
	if hits == 0 {
		t.Fatal("no damage")
	}
	elapsed := time.Since(started)
	users := w.owned
	must(w.close(ctx))
	for _, s := range users {
		rows, e := g.q.InterludeCharacters(ctx, s.user)
		must(e)
		if len(rows) != 1 || position(&rows[0]) != position(s.selected) || rows[0].PosX <= spawnX+1200 {
			t.Fatal("saved position", s.user)
		}
	}
	if len(g.chat)+len(g.active)+len(w.sight.positions)+db.Stats().InUse != 0 {
		t.Fatal("retained sessions")
	}
	runtime.GC()
	runtime.ReadMemStats(&mem)
	slices.Sort(samples)
	pct := func(n int) float64 { return float64(samples[(len(samples)*n+99)/100-1]) / 1e6 }
	t.Logf("pursuit bots=%d groups=%d monsters=%d trips=%d hits=%d pulses=%d elapsed_s=%.2f p50=%.3f p95=%.3f p99=%.3f max=%.3f over100=%d sampled=%d closed_heap=%d workers=%d", bots, groups, lanes, crossings, hits, len(samples), elapsed.Seconds(), pct(50), pct(95), pct(99), pct(100), slow, high, mem.HeapAlloc, runtime.NumGoroutine())
}
