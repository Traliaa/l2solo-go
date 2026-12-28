//go:build localdev && botworldtest

package interlude

import (
	"encoding/json"
	"fmt"
	"maps"
	"testing"
	"time"
)

// Drive the same local world manually between two server runs. Synthetic
// monster hits are scheduled explicitly; player attacks use server rolls.
func testHuntWaves(t *testing.T, g *Game, cycle, cycles, waves int) {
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
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]"), 10: json.RawMessage(fmt.Sprintf(`[{"item_id":1060,"quantity":%d,"equipped_slot":-1}]`, cycles+1))}
	w := localWorld{game: g, parties: make([]botParty, 2)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	now := time.Now()
	pulses := 0
	pulse := func() {
		t.Helper()
		must(w.pulse(now))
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
		n := mob(int32(800+i), tank)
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
		hit(h.visible[int32(800+i)], h, 80)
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
		if len(items) != 1 || items[0].Quantity != int32(cycles+1-cycle) {
			t.Fatal("potion persisted incorrectly", items)
		}
		h.visible = nil
		h.setMana(15)
	}
	// MP below the party threshold must prevent a pull even when a mob
	// is visible. Test both parties with independent common targets.
	wins, assists := 0, 0
	start := now
	for wave := 0; wave < waves; wave++ {
		var targets [2]*npc
		for i := range w.parties {
			n := mob(int32(900+wave*2+i), w.owned[3*i+1])
			targets[i] = n
			for _, s := range w.owned[i*3 : i*3+3] {
				s.visible = map[int32]*npc{n.id: n}
			}
		}
		if wave%3 == 1 {
			for i := range targets {
				tank := w.owned[i*3+1]
				hit(mob(int32(950+i), tank), tank, 50)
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
		var seen [2]bool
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
	must(w.close(ctx))
	if len(g.chat) != 0 || len(g.active) != 0 || len(w.owned) != 0 || len(w.parties) != 0 {
		t.Fatal("sessions retained")
	}
	t.Logf("cycle %d: %d wins, %d tank-led assists, two cancelled heals, two potion debits, %d pulses over %s simulated", cycle, wins, assists, pulses, now.Sub(start))
}
