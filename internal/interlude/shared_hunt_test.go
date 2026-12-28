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

// One set of NPCs in the regular world index, never per-session visibility overrides.
func TestBotSharedHunt(t *testing.T) {
	bots, width, visits := 27, 3, 3
	step := 100 * time.Millisecond
	switch os.Getenv("TEST_BOT_SHARED") {
	case "long":
		bots, width, visits = 1000, 37, 12
	case "peak100":
		bots, width, visits = 5000, 34, 2
	case "peak":
		bots, width, visits = 5000, 34, 2
		// Coarse clock for the high-contention correctness run. Keep
		// the normal 100 ms clock for the sustained latency run.
		step = time.Second
	}
	groups := bots / 3
	ctx := t.Context()
	trace := new(huntQueryTime)
	db := tracedBotWorldDB(t, "TEST_BOT_SHARED_DB", trace)
	g := huntFixture(t, db, groups+bots%3, false)()
	for _, id := range []int32{0, 10} {
		tpl := g.classes[id]
		tpl.pAtk = 50
		g.classes[id] = tpl
	}
	sites := []point{{spawnX, spawnY, spawnZ}, {spawnX + 352, spawnY, spawnZ}}
	g.npcs = cells{}
	pools := make([][]*npc, 2)
	for j, site := range sites {
		k := cellID(site)
		for i := range width {
			n := &npc{id: int32(810000 + j*width + i), point: site, data: &npcData{Type: "Monster", Level: 1}, maxHP: 360, respawn: 24 * time.Hour}
			n.data.Stats.Defence.Physical = 50
			n.data.Reward.XP, n.data.Reward.SP = 1800, 180
			g.npcs[k] = append(g.npcs[k], n)
			g.mobiles = append(g.mobiles, n)
			pools[j] = append(pools[j], n)
		}
		// Only the nearer marker should be visible on each side of the boundary.
		marker := site
		marker.x += int32(2*j-1) * 2048
		cell := cellID(marker)
		g.npcs[cell] = append(g.npcs[cell], &npc{id: int32(820000 + j), point: marker, data: &npcData{Type: "Folk"}})
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	w := localWorld{game: g, parties: make([]botParty, groups)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	for i := 0; i < bots%3; i++ {
		must(w.enterMember(ctx, &w.parties[i], fmt.Sprintf("localbot%ddps", groups+1+i), "dps"))
	}
	type balance struct {
		xp int64
		sp int32
	}
	expected := make(map[*participant]balance)
	team := make(map[*participant]int)
	for i, p := range w.parties {
		for _, s := range p.members {
			team[s.actor] = i
		}
	}
	if len(team) != bots {
		t.Fatal("missing sessions")
	}
	now := time.Now()
	start := now
	var times []time.Duration
	var high uint64
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	wins, slow := 0, 0
	queries := trace.queries.Load()
	owners := make(map[*npc]int)
	assisted := make(map[*npc]int)
	solo := 0
	pulse := func() {
		t.Helper()
		now = now.Add(step)
		begin := time.Now()
		must(w.pulse(now))
		elapsed := time.Since(begin)
		times = append(times, elapsed)
		if elapsed > 100*time.Millisecond {
			slow++
		}
		if len(times)%100 == 0 {
			runtime.ReadMemStats(&after)
			high = max(high, after.HeapAlloc)
		}
		clear(owners)
		for i, p := range w.parties {
			if p.focus != nil {
				if _, ok := owners[p.focus]; ok {
					t.Fatal("duplicate focus", i)
				}
				owners[p.focus] = i
				for _, b := range p.roster {
					if b.Role == "dps" && p.members[b.ID].auto == p.focus {
						if p.focus.damage[w.owned[i*3+1].actor] <= 0 {
							t.Fatal("assist before tank")
						}
						assisted[p.focus] = i
					}
				}
			}
		}
		for _, s := range w.owned {
			if len(s.pending) > 1 {
				t.Fatal("duplicate impact")
			}
		}
	}
	var warm uint64
	workers := runtime.NumGoroutine()
	for visit := range visits {
		j := visit % 2
		served := make([]int, groups)
		for wave := 0; wave < groups/width; wave++ {
			if wave%10 == 0 {
				t.Logf("progress site=%d wave=%d pulses=%d elapsed=%s", j, wave, len(times), time.Since(start))
			}
			clear(assisted)
			for _, n := range pools[j] {
				n.revive = now
				if n.health(now, 0) != n.maxHP {
					t.Fatal("respawn")
				}
				n.ready = now.Add(time.Hour)
			}
			for tick := 0; ; tick++ {
				if tick >= 500 {
					t.Fatal("stalled", visit, wave, len(owners), position(w.owned[0].selected), pools[j][0].hp)
				}
				pulse()
				if !slices.ContainsFunc(pools[j], func(n *npc) bool { return n.hp > 0 }) {
					break
				}
			}
			for _, n := range pools[j] {
				shares, _ := n.split()
				id, ok := assisted[n]
				if !ok || len(shares) == 0 || n.damage[w.owned[3*id+1].actor] <= 0 {
					t.Fatal("missing assist or tank", n.id, len(shares), n.damage)
				}
				if len(shares) == 1 {
					solo++
				}
				served[id]++
				for _, r := range shares {
					if team[r.a] != id {
						t.Fatal("foreign damage")
					}
					b := expected[r.a]
					b.xp += r.xp
					b.sp += r.sp
					expected[r.a] = b
				}
				wins++
			}
			now = now.Add(3 * time.Second)
			pulse()
		}
		for i, count := range served {
			if count != 1 {
				t.Fatal("unfair rotation", visit, i, count)
			}
		}
		for _, s := range w.owned {
			if cellID(position(s.selected)) != cellID(sites[j]) || s.visible[int32(820000+j)] == nil || s.visible[int32(820001-j)] != nil {
				t.Fatal("stale site", s.user, position(s.selected), s.cell)
			}
			for _, n := range g.mobiles {
				if s.visible[n.id] != n {
					t.Fatal("visibility mismatch")
				}
			}
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		if visit == 1 {
			warm = after.HeapAlloc
		}
		if visit > 1 && after.HeapAlloc > warm+(8<<20) || runtime.NumGoroutine() > workers+2 || db.Stats().InUse != 0 {
			t.Fatal("retained resources", visit, after.HeapAlloc)
		}
		t.Logf("visit=%d wins=%d heap=%d workers=%d pulses=%d", visit+1, wins, after.HeapAlloc, runtime.NumGoroutine(), len(times))
	}
	runtime.ReadMemStats(&after)
	queries = trace.queries.Load() - queries
	elapsed := time.Since(start)
	for _, s := range w.owned {
		b := expected[s.actor]
		if s.selected.Xp != b.xp || s.selected.Sp != b.sp {
			t.Fatal("reward mismatch", s.user, b, s.selected.Xp, s.selected.Sp)
		}
	}
	users := w.owned
	must(w.close(ctx))
	for _, s := range users {
		rows, e := g.q.InterludeCharacters(ctx, s.user)
		must(e)
		if len(rows) != 1 || rows[0].Xp != s.selected.Xp || rows[0].Sp != s.selected.Sp || position(&rows[0]) != position(s.selected) {
			t.Fatal("saved state", s.user)
		}
	}
	if len(g.active)+len(g.chat)+len(w.claims)+db.Stats().InUse != 0 {
		t.Fatal("retained sessions")
	}
	runtime.GC()
	var closed runtime.MemStats
	runtime.ReadMemStats(&closed)
	t.Logf("closed heap=%d workers=%d connections=%d", closed.HeapAlloc, runtime.NumGoroutine(), db.Stats().InUse)
	slices.Sort(times)
	pct := func(n int) float64 { return float64(times[(len(times)*n+99)/100-1]) / 1e6 }
	t.Logf("shared bots=%d step_ms=%d tank_only=%d groups=%d targets=%d visits=%d wins=%d pulses=%d sim_s=%.1f elapsed_s=%.2f p50=%.3f p95=%.3f p99=%.3f max=%.3f over100=%d queries=%d sampled=%d alloc_per_pulse=%d gc=%d", bots, step.Milliseconds(), solo, groups, width, visits, wins, len(times), now.Sub(start).Seconds(), elapsed.Seconds(), pct(50), pct(95), pct(99), pct(100), slow, queries, high, (after.TotalAlloc-before.TotalAlloc)/uint64(len(times)), after.NumGC-before.NumGC)
}
