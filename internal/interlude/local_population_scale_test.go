//go:build localdev && botworldtest

package interlude

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Only count known statement families, never parameters. Inventory excludes
// transaction control and includes reloads after successful party pickups.
type populationTrace struct {
	huntQueryTime
	memory, inventory, reserve atomic.Int64
}

func (q *populationTrace) TraceQueryStart(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	var counter *atomic.Int64
	switch {
	case strings.Contains(d.SQL, "INSERT INTO public.local_bot_relations"):
		counter = &q.memory
	case strings.Contains(d.SQL, "LEFT JOIN public.local_bot_relations"):
		counter = &q.reserve
	case strings.Contains(d.SQL, "PartyGoods") || strings.Contains(d.SQL, "PartyCoin") || strings.Contains(d.SQL, "ListInterludeItems") || strings.Contains(d.SQL, "PickInterludeAdena") || strings.Contains(d.SQL, "AddInterludeStack") || strings.Contains(d.SQL, "owner_name=$2 FOR UPDATE"):
		counter = &q.inventory
	}
	return q.huntQueryTime.TraceQueryStart(context.WithValue(ctx, sqlPhase{}, counter), c, d)
}
func (q *populationTrace) TraceQueryEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryEndData) {
	if counter, _ := ctx.Value(sqlPhase{}).(*atomic.Int64); counter != nil {
		counter.Add(time.Since(ctx.Value(huntQueryStart{}).(time.Time)).Nanoseconds())
	}
	q.huntQueryTime.TraceQueryEnd(ctx, c, d)
}

// The test alone exceeds the listener cap. One owner loop, one shared
// world, flat terrain and a reserve in the first hundred hunting grounds.
func TestPopulationScale(t *testing.T) {
	q := new(populationTrace)
	env := "TEST_POPULATION_SCALE_DB"
	mixed := os.Getenv("TEST_GOODS_SCALE_DB") != ""
	if mixed {
		env = "TEST_GOODS_SCALE_DB"
	}
	db := tracedBotWorldDB(t, env, q)
	// CPU deltas cover the primary inventory connection. The independent
	// journal writer is included in query counts, WAL and relation size.
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const groups = 1000
	g := huntFixture(t, db, groups+100, false)()
	configureHunt(g, groups)
	populationFixture(t, g)
	flat := g.geo
	g.geo = &region{lookup: func([2]int32) *region { return flat }}
	_, err := db.ExecContext(ctx, `WITH sites AS (SELECT object_id, ((substring(owner_name from '[0-9]+')::int-1)%1000) AS i FROM interlude_characters WHERE owner_name LIKE 'localbot%')
 UPDATE interlude_characters c SET xp=0,pos_x=-95000+4096*(i%32),pos_y=100000+4096*(i/32) FROM sites WHERE sites.object_id=c.object_id`)
	must(err)
	setupHuntDrops(g, mixed)
	w := localWorld{game: g, population: &localPopulation{}, squad: make(map[*play]*localPartner), parties: make([]botParty, groups)}
	var pid int
	must(db.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid))
	var prev time.Time
	var queries, wal, commits, rollbacks, hits, reads, changed int64
	var elapsed time.Duration
	var cpu [2]float64
	report := func(label string) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		now := time.Now()
		duration := now.Sub(prev).Seconds()
		calls, wait := q.queries.Load(), q.elapsed()
		var cost [2]float64
		for i, id := range []int{os.Getpid(), pid} {
			raw, e := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(id), "-o", "time=", "-o", "rss=").Output()
			must(e)
			fields := strings.Fields(string(raw))
			if len(fields) != 2 {
				t.Fatal("unexpected ps output", fields)
			}
			var total float64
			for _, part := range strings.Split(fields[0], ":") {
				v, err := strconv.ParseFloat(part, 64)
				must(err)
				total = total*60 + v
			}
			cost[i] = (total - cpu[i]) * 100 / duration
			cpu[i] = total
			t.Log(label, [2]string{"Go", "PG backend"}[i], "RSS KiB", fields[1])
		}
		var nextWAL, nextCommits, nextRollbacks, nextHits, nextReads, nextChanged int64
		_, err := db.ExecContext(ctx, "SELECT pg_stat_force_next_flush()")
		must(err)
		must(db.QueryRowContext(ctx, `SELECT pg_wal_lsn_diff(pg_current_wal_insert_lsn(),'0/0')::bigint,xact_commit,xact_rollback,blks_hit,blks_read,tup_inserted+tup_updated+tup_deleted FROM pg_stat_database WHERE datname=current_database() AND pg_backend_pid()=$1`, pid).Scan(&nextWAL, &nextCommits, &nextRollbacks, &nextHits, &nextReads, &nextChanged))
		t.Log(label, "memory writes", time.Duration(q.memory.Swap(0)), "inventory", time.Duration(q.inventory.Swap(0)), "pool scan", time.Duration(q.reserve.Swap(0)))
		if !prev.IsZero() {
			t.Logf("%s %.2fs GoCPU=%.1f%% PGbackendCPU=%.1f%% heap=%.1fMiB gc=%d queries=%d qps=%.0f SQL=%v commits=%d rollback=%d hits=%d reads=%d rowWrites=%d WAL=%.2fMiB pool=%+v", label, duration, cost[0], cost[1], float64(m.HeapAlloc)/1048576, m.NumGC, calls-queries, float64(calls-queries)/duration, wait-elapsed, nextCommits-commits, nextRollbacks-rollbacks, nextHits-hits, nextReads-reads, nextChanged-changed, float64(nextWAL-wal)/1048576, db.Stats())
			if nextRollbacks != rollbacks {
				t.Error("unexpected rollback")
			}
		}
		prev, queries, elapsed = time.Now(), q.queries.Load(), q.elapsed()
		wal, commits, rollbacks, hits, reads, changed = nextWAL, nextCommits, nextRollbacks, nextHits, nextReads, nextChanged
	}
	report("seed")
	must(w.enter(ctx))
	report("formation")
	check := func() {
		seen := map[int32]bool{}
		for i := range w.parties {
			p := &w.parties[i]
			if len(p.roster) != 3 || len(p.members) != 3 {
				t.Fatal("short party", i)
			}
			roles := map[string]bool{}
			for _, b := range p.roster {
				roles[b.Role] = true
			}
			if !roles["tank"] || !roles["dps"] || !roles["healer"] {
				t.Fatal("missing role", i)
			}
			r := p.members[p.roster[0].ID].actor.roster()
			if r == nil || len(r.members) != 3 {
				t.Fatal("native roster", i)
			}
			for _, a := range r.members {
				s := p.members[int64(a.id)]
				if seen[a.id] || a.roster() != r || s == nil || !s.inside || !g.active[s.user] || a.here.Load() == nil {
					t.Fatal("invalid active bot", i)
				}
				seen[a.id] = true
			}
		}
		if len(seen) != 3000 || len(g.active) != 3000 || len(w.owned) != 3000 {
			t.Fatal("reservation count")
		}
	}
	check()
	dead := make([]bool, len(g.mobiles))
	var kills, lastXP, lastCoins int64
	const interval = 100 * time.Millisecond
	for phase, label := range []string{"hunt", "churn", "recovery"} {
		start := time.Now()
		ticker := time.NewTicker(interval)
		var times, replacements []time.Duration
		over, swaps := 0, 0
		for time.Since(start) < 20*time.Second {
			<-ticker.C
			now := time.Now()
			var gone []string
			if phase == 1 && swaps < 100 && time.Since(start) >= time.Duration(swaps/10)*time.Second {
				for range 10 {
					p := &w.parties[swaps]
					s := p.members[p.roster[swaps%3].ID]
					gone = append(gone, s.user)
					s.leave()
					swaps++
				}
			}
			must(w.pulse(now))
			dt := time.Since(now)
			times = append(times, dt)
			if dt > interval {
				over++
			}
			for i, n := range g.mobiles {
				if !dead[i] && n.hp == 0 {
					kills++
				}
				dead[i] = n.hp == 0
			}
			if len(gone) > 0 {
				replacements = append(replacements, dt)
				check()
				for _, u := range gone {
					if g.active[u] {
						t.Fatal("still active", u)
					}
				}
			}
		}
		ticker.Stop()
		slices.Sort(times)
		if len(replacements) > 0 {
			slices.Sort(replacements)
			t.Log("replacement pulses", replacements)
		}
		// Nearest rank over completed pulses. Also report the count since
		// the ticker drops deadlines when a pulse runs long.
		percentile := func(rank int) time.Duration { return times[(len(times)*rank-1)/100] }
		t.Logf("%s ticks=%d over100ms=%d p50=%v p95=%v p99=%v max=%v swaps=%d", label, len(times), over, percentile(50), percentile(95), percentile(99), times[len(times)-1], swaps)
		if phase == 1 && swaps != 100 {
			t.Error("incomplete churn")
		}
		report(label)
		check()
		var trained, xp, coins int64
		must(db.QueryRowContext(ctx, "SELECT count(*),sum(xp) FROM interlude_characters WHERE xp>0").Scan(&trained, &xp))
		must(db.QueryRowContext(ctx, "SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE item_id=57").Scan(&coins))
		t.Log(label, "kills", kills, "expired", w.expiredAdena, "rewarded", trained, "xp", xp, "adena", coins, "ground", len(g.ground.items))
		left := map[int32]int64{}
		for _, v := range g.ground.items {
			left[v.item] += int64(v.count)
		}
		if mixed {
			var materials, equipment, bad int64
			must(db.QueryRowContext(ctx, `SELECT coalesce(sum(quantity) FILTER(WHERE item_id=1870),0),count(*) FILTER(WHERE item_id=1),count(*) FILTER(WHERE item_id=1 AND quantity<>1) FROM interlude_items`).Scan(&materials, &equipment, &bad))
			t.Log(label, "materials", materials, "equipment", equipment, "ground", left)
			if materials+left[1870] != 3*kills || equipment+left[1] != kills || bad != 0 || materials == 0 || equipment == 0 {
				t.Error("item balance")
			}
		}
		if coins+left[57]+w.expiredAdena != kills*30 {
			t.Error("adena balance")
		}
		if trained < 3000 || (phase == 2 && trained != 3100) || coins <= lastCoins || xp <= lastXP {
			t.Error("hunt incomplete")
		}
		lastXP, lastCoins = xp, coins
	}
	must(w.close(ctx))
	if len(g.active) != 0 {
		t.Error("session leak")
	}
	report("exit")
	var pending, done, size int64
	must(db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE delivered_at IS NULL),count(delivered_at),pg_total_relation_size('public.local_loot_journal') FROM public.local_loot_journal`).Scan(&pending, &done, &size))
	t.Log("journal pending", pending, "delivered", done, "bytes", size)
	if pending != 0 || done == 0 {
		t.Fatal("unsettled loot journal")
	}
}

func setupHuntDrops(g *Game, mixed bool) {
	if mixed {
		g.defs[1870] = itemDef{slot: -1, stackable: true}
		g.defs[1] = itemDef{slot: 7, weaponType: "SWORD"}
	}
	g.npcs = cells{}
	for i, n := range g.mobiles {
		n.point = point{-95000 + 4096*int32(i/2%32) + 140 + 250*int32(i%2), 100000 + 4096*int32(i/2/32), spawnZ}
		n.data.Stats.Attack.Power = 3
		n.data.Groups[0].Items[0].Min = 30
		n.data.Groups[0].Items[0].Max = 30
		if mixed {
			n.data.Groups = append(n.data.Groups, dropGroup{Chance: 100, Items: []dropEntry{{ID: 1870, Min: 3, Max: 3, Chance: 100}}}, dropGroup{Chance: 100, Items: []dropEntry{{ID: 1, Min: 1, Max: 1, Chance: 100}}})
		}
		g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
	}
}
