//go:build localdev && botworldtest

package interlude

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
)

func TestSpoilCrash(t *testing.T) {
	if phase := os.Getenv("TEST_SPOIL_PHASE"); phase != "" {
		runSpoilPhase(t, phase, false)
		return
	}
	db := seedJournal(t)
	for _, phase := range []string{"death", "rollback", "paid", "finish", "again"} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSpoilCrash$", "-test.v")
		cmd.Env = append(os.Environ(), "TEST_SPOIL_PHASE="+phase)
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		killed := errors.As(err, &exit) && exit.ExitCode() == -1 && strings.Contains(string(out), "kill boundary "+phase)
		wantCrash := phase != "finish" && phase != "again"
		if wantCrash != killed || !wantCrash && err != nil || strings.Contains(string(out), "DATA RACE") {
			t.Fatalf("%s %v %s", phase, err, out[max(0, len(out)-1400):])
		}
		var bodies, spent, mats, swords, players, paid int
		err = db.QueryRowContext(t.Context(), `SELECT count(*),count(*) FILTER(WHERE swept),
  (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE item_id=1870),
  (SELECT count(DISTINCT object_id) FROM interlude_items WHERE item_id=1 AND quantity=1),
  (SELECT count(*) FROM interlude_items i JOIN interlude_characters c ON i.character_id=c.object_id WHERE c.owner_name IN ('guestone','guesttwo') AND item_id=1870 AND quantity=3),
  (SELECT count(*) FROM interlude_characters WHERE xp>0)
  FROM public.spoil_corpses`).Scan(&bodies, &spent, &mats, &swords, &players, &paid)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("phase=%s bots=3000 TCP=2 rewarded=%d bodies=%d swept=%d materials=%d unique_swords=%d player_stacks=%d", phase, paid, bodies, spent, mats, swords, players)
		want := map[string]int{"paid": 1, "finish": 1002, "again": 1002}[phase]
		if bodies != 1002 || paid != 3002 || spent != want || mats != want*3 || swords != want || players != min(want, 2) {
			t.Fatal("spoil balance")
		}
		if phase == "death" {
			if e := goose.Down(db, "migrations"); e == nil || !strings.Contains(e.Error(), "active spoil") {
				t.Fatal("unsafe downgrade", e)
			}
		}
	}
}

func runSpoilPhase(t *testing.T, phase string, combined bool) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	trace := &killBoundary{phase: phase, simultaneous: combined}
	db := openBotWorldDB(t, journalDB, trace)
	g := huntFixture(t, db, 0, false)()
	configureHunt(g, journalGroups)
	flat := g.geo
	g.geo = &region{lookup: func([2]int32) *region { return flat }}
	setupHuntDrops(g, true)
	tpl := g.classes[0]
	for _, id := range []int32{254, 42} {
		tpl.skills = append(tpl.skills, skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1, Attack: &attackSkill{id: id, rank: 1, magicLevel: 20, hit: 100, reach: 100, escape: 200, cost: 1}})
	}
	g.classes[0] = tpl
	var targets []*npc
	for i := range 2 {
		n := &npc{id: 920000 + int32(i), point: point{int32(i*20 + 5), 0, spawnZ}, hp: 5, maxHP: 5, data: &npcData{Type: "Monster", Level: 1, ID: 21001}}
		n.data.Stats.Defence.Physical = 1
		n.data.Reward.XP = 100
		g.mobiles = append(g.mobiles, n)
		targets = append(targets, n)
	}
	for _, n := range g.mobiles {
		n.respawn = 5 * time.Minute
		if !combined {
			n.data.Groups = nil
		} else if n.id == 920000 || n.id == 920001 {
			n.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Min: 17, Max: 17, Chance: 100}}}}
		}
		n.data.Spoil = []dropEntry{{ID: 1870, Min: 3, Max: 3, Chance: 100}, {ID: 1, Min: 1, Max: 1, Chance: 100}}
	}
	w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, journalGroups)}
	must(w.enter(ctx))
	if len(w.owned) != 3000 {
		t.Fatal("missing bots")
	}
	var coins int32
	if combined && phase != "death" && phase != "pickup" {
		coins = 17
	}
	clients := connectGuests(t, ctx, g, phase != "death", coins)
	if combined {
		fmt.Println("sessions ready", phase)
	}
	skill := func(c *guest, n *npc, id int32) {
		must(c.send(packet{4}.ints(n.id, 0, 0, spawnZ).bytes(0), packet{0x2f}.ints(id, 0).bytes(0)))
		c.wait(t, 0x76)
	}
	now := time.Now()
	if phase == "death" {
		for i, c := range clients {
			skill(c, targets[i], 254)
		}
		for _, n := range targets {
			for n.health(time.Now(), 0) > 0 && time.Since(now) < 8*time.Second {
				time.Sleep(10 * time.Millisecond)
			}
			n.mu.Lock()
			ok := n.hp == 0 && n.spoil != nil && n.corpseToken != ""
			n.mu.Unlock()
			if !ok {
				t.Fatal("player kill failed")
			}
		}
		for i, p := range w.parties {
			n := g.mobiles[2*i]
			n.spoil = &spoilClaim{owner: p.members[p.roster[0].ID].actor.id}
			for j, b := range p.roster {
				s := p.members[b.ID]
				s.writes = &w.writes
				damage := n.maxHP / 3
				if j == 2 {
					damage = n.hp
				}
				must(s.land(n, now, damage))
			}
		}
		if len(w.writes.kills) != 1000 {
			t.Fatal("kill count")
		}
		trace.spoilArmed.Store(true)
		must(w.writes.flush(ctx, g, 30*time.Second))
		t.Fatal("missed death crash")
	}
	if combined && phase == "pickup" {
		combinedPickup(t, &w, clients, now)
		t.Fatal("missed pickup crash")
	}
	if combined {
		g.ground.Lock()
		left := len(g.ground.items)
		g.ground.Unlock()
		if left != 0 {
			t.Fatal("restored collected loot", left)
		}
	}
	if phase == "rollback" {
		if combined {
			for i, p := range w.parties {
				var mats, gear int32
				for _, b := range p.roster {
					member := p.members[b.ID]
					if member.count(57) != 10 {
						t.Fatal("ordinary adena", i)
					}
					mats += member.count(1870)
					gear += spoilSwords(member)
				}
				if mats != 3 || gear != 1 {
					t.Fatal("ordinary goods", i, mats, gear)
				}
			}
		}
		trace.spoilArmed.Store(true)
		must(w.owned[0].sweep(g.mobiles[0], now))
		t.Fatal("missed rollback crash")
	}
	if phase == "paid" {
		trace.spoilArmed.Store(true)
		skill(clients[0], targets[0], 42)
		clients[0].probe(t)
		t.Fatal("missed committed crash")
	}
	for i, c := range clients {
		skill(c, targets[i], 42)
		c.probe(t)
		skill(c, targets[i], 42)
		c.probe(t)
		must(c.send(packet{15}))
		frame := c.wait(t, 0x1b)
		var mats, gear uint32
		for off := 5; off+36 <= len(frame); off += 36 {
			switch le.Uint32(frame[off+6:]) {
			case 1870:
				mats += le.Uint32(frame[off+10:])
			case 1:
				gear += le.Uint32(frame[off+10:])
			}
		}
		if mats != 3 || gear != 1 {
			t.Fatal("wire inventory", c.id, mats, gear)
		}
	}
	for i, p := range w.parties {
		n := g.mobiles[2*i]
		if phase == "finish" {
			other := w.owned[(3*i+3)%3000]
			must(other.sweep(n, now))
			if n.spoil == nil {
				t.Fatal("foreign sweep")
			}
		}
		s := p.members[p.roster[1].ID]
		must(s.sweep(n, now))
		must(s.sweep(n, now))
		if n.spoil != nil {
			t.Fatal("unsettled corpse")
		}
		var materials, gear int32
		for _, b := range p.roster {
			m := p.members[b.ID]
			must(m.syncPartyLoot())
			materials += m.count(1870)
			gear += spoilSwords(m)
		}
		wantGear := int32(1)
		if combined {
			for _, b := range p.roster {
				if p.members[b.ID].count(57) != 10 {
					t.Fatal("adena", i)
				}
			}
			wantGear = 2
		}
		if materials != 3*wantGear || gear != wantGear {
			t.Fatal("wrong party inventory", i, materials, gear)
		}
	}
	for _, c := range clients {
		must(c.Close())
	}
	clients[0].stop()
}

// count returns only the first matching stack. Each sword has its own object ID.
func spoilSwords(m *play) int32 {
	var total int32
	for _, item := range m.bag() {
		if item.ItemID == 1 {
			total += item.Quantity
		}
	}
	return total
}

func TestSpoilGuards(t *testing.T) {
	db := botWorldDB(t, "TEST_SPOIL_GUARDS_DB")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	world := huntFixture(t, db, 1, false)
	fresh := func() *Game {
		g := world()
		configureHunt(g, 1)
		g.defs[1870] = itemDef{slot: -1, stackable: true}
		g.mobiles[0].spawnSlot = "fixture/a"
		g.mobiles[1].spawnSlot = "fixture/b"
		return g
	}
	g := fresh()
	w := localWorld{game: g, parties: make([]botParty, 1)}
	must(w.enter(ctx))
	s := w.owned[0]
	now := time.Now().UTC()
	for _, n := range g.mobiles {
		n.respawn = time.Minute
		n.moved.Store(&point{spawnX, spawnY, spawnZ})
		n.data.Groups = nil
		n.data.Spoil = []dropEntry{{ID: 1870, Min: 2, Max: 9, Chance: 100}}
		n.spoil = &spoilClaim{owner: s.actor.id}
		must(s.land(n, now, n.hp))
	}
	first := g.mobiles[0]
	second := g.mobiles[1]
	restored := fresh()
	restored.mobiles[0].id += 5000
	must(restored.restoreVisible(ctx))
	r := restored.mobiles[0]
	if r.hp != 0 || r.location() != first.location() || r.spoil.loot[1870] != first.spoil.loot[1870] || r.corpseToken != first.corpseToken || !r.revive.Equal(first.revive) {
		t.Fatal("corpse changed after reload")
	}
	s.visible = map[int32]*npc{second.id: second}
	if !s.consumeBodyAt(second, second.location(), now, 100, true) {
		t.Fatal("body consumption")
	}
	must(s.sweep(second, now))
	if s.count(1870) != 0 {
		t.Fatal("swept consumed corpse")
	}
	reboot := fresh()
	must(reboot.restoreVisible(ctx))
	if !reboot.mobiles[1].consumedBody || reboot.mobiles[1].spoil != nil {
		t.Fatal("consumed body restored")
	}
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	_, err = tx.ExecContext(ctx, "CREATE SCHEMA other_world; SET LOCAL search_path=other_world")
	must(err)
	if err = takeSpoil(ctx, g.q.WithTx(tx), first.corpseToken); !errors.Is(err, errRefused) {
		t.Fatal("cross-world sweep", err)
	}
	must(tx.Rollback())
	tx, err = db.BeginTx(ctx, nil)
	must(err)
	must(takeSpoil(ctx, g.q.WithTx(tx), first.corpseToken))
	must(tx.Rollback())
	var wg sync.WaitGroup
	var paid atomic.Int32
	for range 16 {
		wg.Go(func() {
			tx, e := db.BeginTx(ctx, nil)
			if e != nil {
				t.Error(e)
				return
			}
			defer func() { _ = tx.Rollback() }()
			q := g.q.WithTx(tx)
			e = takeSpoil(ctx, q, first.corpseToken)
			if errors.Is(e, errRefused) {
				return
			}
			if e == nil {
				e = s.give(ctx, q, 1870, first.spoil.loot[1870])
			}
			if e == nil {
				e = tx.Commit()
			}
			if e != nil {
				t.Error(e)
				return
			}
			paid.Add(1)
		})
	}
	wg.Wait()
	if paid.Load() != 1 {
		t.Fatal("concurrent winners", paid.Load())
	}
	must(s.sweep(first, now))
	must(s.loadBags(ctx))
	if s.count(1870) != first.spoil.loot[1870] {
		t.Fatal("duplicate sweep")
	}
	if r.health(r.revive, 0) == 0 || r.spoil != nil || r.corpseToken != "" {
		t.Fatal("stale claim after respawn")
	}
	_, err = db.ExecContext(ctx, "UPDATE public.spoil_corpses SET expires_at=now()-interval '1 second'")
	must(err)
	empty := fresh()
	must(empty.restoreVisible(ctx))
	for _, n := range empty.mobiles {
		if n.hp == 0 {
			t.Fatal("expired corpse loaded")
		}
	}
	must(goose.Down(db, "migrations"))
	must(goose.Up(db, "migrations"))
	t.Log("16 concurrent attempts, one payout, stable spawn, rollback, world isolation, body consumption, expiry and downgrade verified")
}
