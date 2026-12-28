//go:build localdev && botworldtest

package interlude

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Measure client-side pgx query intervals without retaining SQL or parameters.
type huntQueryTime struct{ ns, queries atomic.Int64 }
type huntQueryStart struct{}

func (q *huntQueryTime) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, huntQueryStart{}, time.Now())
}
func (q *huntQueryTime) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	q.queries.Add(1)
	q.ns.Add(time.Since(ctx.Value(huntQueryStart{}).(time.Time)).Nanoseconds())
}
func (q *huntQueryTime) elapsed() time.Duration {
	if q == nil {
		return 0
	}
	return time.Duration(q.ns.Load())
}

// Drive the same local world manually between two server runs. Synthetic
// monster hits are scheduled explicitly; player attacks use server rolls.
type huntLoad struct {
	trace                       *huntQueryTime
	groups, waves, stock, extra int
	used                        []int
}

func testHuntWaves(t *testing.T, g *Game, cycle int, load huntLoad) {
	t.Helper()
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	g.classes = maps.Clone(g.classes)
	for _, id := range []int32{0, 10} {
		tpl := g.classes[id]
		tpl.pAtk = 50
		tpl.gains = map[int]levelGain{1: {MPRegen: 12, HPRegen: 12}}
		if id == 10 {
			tpl.skills = []skillDefinition{
				{ID: 1011, DisplayLevel: 7, Bonus: 121, Cost: 24, Hit: 5000, Delay: 10000, RawRange: "600"},
				{ID: 1016, DisplayLevel: 1, Cost: 59, Hit: 6000, Delay: 120000, RawRange: "400"},
			}
		}
		g.classes[id] = tpl
	}
	g.defs = itemDefs{1060: {slot: -1, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}}
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]"), 10: json.RawMessage(fmt.Sprintf(`[{"item_id":1060,"quantity":%d,"equipped_slot":-1}]`, load.stock))}
	w := localWorld{game: g, parties: make([]botParty, load.groups)}
	defer func() { must(w.close(ctx)) }()
	started := time.Now()
	must(w.enter(ctx))
	// Fill non-multiples of three with one more fighter in each of the
	// first parties. The extra accounts follow the same entry and reward path.
	for i := 0; i < load.extra; i++ {
		must(w.enterMember(ctx, &w.parties[i], fmt.Sprintf("localbot%ddps", load.groups+1+i), "dps"))
	}
	entry := time.Since(started)
	if len(g.active) != load.groups*3+load.extra || len(g.chat) != len(g.active) {
		t.Fatal("missing session")
	}
	type balance struct {
		xp int64
		sp int32
	}
	expected := make(map[*participant]balance, len(w.owned))
	for _, s := range w.owned {
		expected[s.actor] = balance{s.selected.Xp, s.selected.Sp}
	}
	var queries int64
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	var latencies []time.Duration
	var slow, slowWave int
	phase := -1
	var worst, worstSQL, slowTime, slowSQL time.Duration
	var nonSQL []time.Duration
	var high uint64
	if len(load.used) != load.groups {
		t.Fatal("missing stock history")
	}
	now := time.Now()
	pulses := 0
	pulse := func() {
		t.Helper()
		var count int64
		if load.trace != nil {
			count = load.trace.queries.Load()
		}
		prior := load.trace.elapsed()
		begin := time.Now()
		must(w.pulse(now))
		elapsed := time.Since(begin)
		sqlTime := load.trace.elapsed() - prior
		if load.trace != nil {
			queries += load.trace.queries.Load() - count
		}
		nonSQL = append(nonSQL, max(0, elapsed-sqlTime))
		latencies = append(latencies, elapsed)
		if elapsed > worst {
			worst, slowWave = elapsed, phase
			worstSQL = sqlTime
		}
		if elapsed > 100*time.Millisecond {
			slow++
			slowTime += elapsed
			slowSQL += sqlTime
		}
		if pulses%100 == 0 {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			high = max(high, m.HeapAlloc)
		}
		pulses++
		for _, s := range w.owned {
			if len(s.pending) > 1 {
				t.Fatal("duplicate pending", s.user)
			}
		}
	}
	advance := func(d time.Duration) { now = now.Add(d); pulse() }
	mob := func(id int32, s *play) *npc {
		n := &npc{id: id, point: position(s.selected), data: &npcData{Type: "Monster", Level: 1}, hp: 1800, maxHP: 1800, respawn: time.Hour}
		n.data.Stats.Defence.Physical = 50
		n.data.Reward.XP, n.data.Reward.SP = 1800, 180
		n.ready = now.Add(time.Hour)
		return n
	}
	hit := func(n *npc, s *play, amount int32) {
		n.victim, n.amount, n.hit = s.actor, amount, now
		n.hate = map[*participant]int64{s.actor: 1}
		must(s.respond(n, now))
	}
	for i := range w.parties {
		tank, h := w.owned[3*i+1], w.owned[3*i+2]
		n := mob(int32(600000+i), tank)
		h.visible = map[int32]*npc{n.id: n}
		hit(n, tank, 50)
		h.setMana(35)
	}
	pulse()
	for i := range w.parties {
		h := w.owned[3*i+2]
		if len(h.pending) != 0 || h.mp != 35 {
			t.Fatal("routine heal spent emergency reserve")
		}
		h.setMana(100)
	}
	pulse()
	for i := range w.parties {
		h := w.owned[3*i+2]
		if len(h.pending) != 1 || h.pending[0].heal == nil {
			t.Fatal("missing heal")
		}
		hit(h.visible[int32(600000+i)], h, 80)
	}
	pulse()
	pulse()
	for i := range w.parties {
		h := w.owned[3*i+2]
		if len(h.pending) != 0 || h.mp != 100 || h.target != 0 || h.potion.next.IsZero() {
			t.Fatal("danger interrupt", h.user, h.mp, h.target)
		}
		items, e := g.q.ListInterludeItems(ctx, h.user)
		must(e)
		load.used[i]++
		if len(items) != 1 || items[0].Quantity != int32(load.stock-load.used[i]) {
			t.Fatal("potion persisted incorrectly", items)
		}
		h.visible = nil
		h.setMana(15)
	}
	// MP below the party threshold must prevent a pull even when a mob
	// is visible. Each party has its own target in the shared world.
	wins, assists := 0, 0
	start := now
	for wave := 0; wave < load.waves; wave++ {
		phase = wave + 1
		targets := make([]*npc, load.groups)
		for i := range w.parties {
			n := mob(int32(800000+wave*load.groups+i), w.owned[3*i+1])
			targets[i] = n
			for _, s := range w.parties[i].members {
				s.visible = map[int32]*npc{n.id: n}
			}
		}
		if wave%3 == 1 {
			for i := range targets {
				tank := w.owned[i*3+1]
				hit(mob(int32(700000+i), tank), tank, 50)
			}
			pulse()
			for i := range w.parties {
				if len(w.owned[i*3+2].pending) != 1 || w.owned[i*3+1].auto != nil {
					t.Fatal("pull before ally ready")
				}
			}
			advance(5 * time.Second)
			for i := range w.parties {
				tank, h := w.owned[i*3+1], w.owned[i*3+2]
				if tank.health != 100 || h.mp != 76 || len(h.pending) != 0 {
					t.Fatal("heal debit", tank.health, h.mp)
				}
			}
		}
		pulse()
		if wave == 0 {
			for i := range w.parties {
				if !w.parties[i].resting || w.owned[3*i+1].auto != nil {
					t.Fatal("pulled while exhausted")
				}
			}
			for range 22 {
				advance(time.Second)
			}
			for i := range w.parties {
				h := w.owned[3*i+2]
				if h.mp < 95 || h.health < 95 || !h.potion.next.IsZero() {
					t.Fatal("failed to recover", h.mp, h.health)
				}
			}
		}
		seen := make([]bool, load.groups)
		for tick := 0; tick < 1000; tick++ {
			done := true
			for i, n := range targets {
				if n.hp == 0 {
					continue
				}
				done = false
				dd, tank, h := w.owned[3*i], w.owned[3*i+1], w.owned[3*i+2]
				if h.auto != nil {
					t.Fatal("healer attacked")
				}
				if dd.auto != nil && !seen[i] {
					if dd.auto != n || botEnemy(n) != tank.actor || n.damage[tank.actor] <= 0 {
						t.Fatal("premature assist")
					}
					seen[i] = true
					assists++
					// A change of aggro must pause DD without cancelling a launched hit.
					n.hate[dd.actor] = n.hate[tank.actor] + 1
					must(w.parties[i].step(now))
					if dd.auto != nil {
						t.Fatal("assist continued after aggro loss")
					}
				}
			}
			if done {
				break
			}
			advance(100 * time.Millisecond)
		}
		for i, n := range targets {
			if !seen[i] || n.hp != 0 || n.damage[w.owned[i*3].actor] <= 0 {
				t.Fatal("incomplete encounter", i, wave, n.hp, n.damage)
			}
			shares, _ := n.split()
			if len(shares) != len(w.parties[i].members)-1 {
				t.Fatal("missing kill shares", i, wave)
			}
			for _, r := range shares {
				b := expected[r.a]
				b.xp += r.xp
				b.sp += r.sp
				expected[r.a] = b
			}
			wins++
		}
		advance(3 * time.Second)
		for _, s := range w.owned {
			if s.auto != nil || len(s.pending) != 0 {
				t.Fatal("combat state retained")
			}
		}
	}
	for i := range w.parties {
		if w.parties[i].focus != nil {
			t.Fatal("retained dead focus")
		}
	}
	for _, s := range w.owned {
		rows, e := g.q.InterludeCharacters(ctx, s.user)
		must(e)
		b := expected[s.actor]
		if len(rows) != 1 || rows[0].Xp != b.xp || rows[0].Sp != b.sp || s.selected.Xp != b.xp || s.selected.Sp != b.sp {
			t.Fatal("reward mismatch", s.user, b, rows, s.selected.Xp, s.selected.Sp)
		}
	}
	must(w.close(ctx))
	if len(g.chat) != 0 || len(g.active) != 0 || len(w.owned) != 0 || len(w.parties) != 0 {
		t.Fatal("sessions retained")
	}
	if wins != load.groups*load.waves || assists != wins {
		t.Fatal("incomplete waves", wins, assists)
	}
	runtime.ReadMemStats(&after)
	slices.Sort(latencies)
	slices.Sort(nonSQL)
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	pct := func(n int) float64 { return ms(latencies[(pulses*n+99)/100-1]) }
	t.Logf("hunt stage=%d groups=%d bots=%d wins=%d assists=%d debits=%d interrupted=%d pulses=%d simulated_s=%.1f entry_ms=%.2f total_ms=%.2f p50_ms=%.3f p95_ms=%.3f p99_ms=%.3f max_ms=%.3f over100=%d worst_wave=%d worst_sql_ms=%.3f slow_ms=%.2f slow_sql_ms=%.2f other99_ms=%.3f sampled_heap=%d alloc_per_pulse=%d gc=%d queries=%d", cycle, load.groups, load.groups*3+load.extra, wins, assists, load.groups, load.groups, pulses, now.Sub(start).Seconds(), ms(entry), ms(time.Since(started)), pct(50), pct(95), pct(99), pct(100), slow, slowWave, ms(worstSQL), ms(slowTime), ms(slowSQL), ms(nonSQL[(99*pulses+99)/100-1]), high, (after.TotalAlloc-before.TotalAlloc)/uint64(pulses), after.NumGC-before.NumGC, queries)
}
