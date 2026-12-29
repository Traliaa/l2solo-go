//go:build localdev && botworldtest

package interlude

import (
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Use a fresh cluster: the test commits both mixed inventory changes and XP.
func TestBotWorldWrites(t *testing.T) {
	db := botWorldDB(t, "TEST_BOT_WRITES_DB")
	g := huntFixture(t, db, 1, false)()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g.defs = itemDefs{1060: {slot: -1, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}}
	g.kits = map[int32]json.RawMessage{
		0:  json.RawMessage(`[{"item_id":1060,"quantity":3,"equipped_slot":-1}]`),
		10: json.RawMessage(`[{"item_id":1060,"quantity":1,"equipped_slot":-1}]`),
	}
	w := localWorld{game: g, parties: make([]botParty, 1)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	dd, tank, heal := w.owned[0], w.owned[1], w.owned[2]
	b := &w.writes
	now := time.Now()
	queue := func(s *play) {
		t.Helper()
		s.writes = b
		must(s.process(ctx, packet{0x14}.ints(s.bag()[0].ObjectID, 0)))
		s.writes = nil
	}
	check := func(s *play, qty int32, active bool) {
		t.Helper()
		items, e := g.q.ListInterludeItems(ctx, s.user)
		must(e)
		if (qty == 0 && (len(items) != 0 || len(s.bag()) != 0)) ||
			(qty > 0 && (len(items) != 1 || items[0].Quantity != qty || len(s.bag()) != 1 || s.bag()[0].Quantity != qty)) ||
			s.potion.next.IsZero() == active {
			t.Fatalf("potion mismatch %s, expected %d active=%t", s.user, qty, active)
		}
	}
	queue(dd)
	queue(dd)
	if b.flush(ctx, g, 0) == nil {
		t.Fatal("duplicate accepted")
	}
	check(dd, 3, false)
	// A stale stack must roll back valid debits in the same batch.
	queue(dd)
	queue(tank)
	tank.bag()[0].Quantity = 2
	if b.flush(ctx, g, 0) == nil {
		t.Fatal("stale stack accepted")
	}
	tank.bag()[0].Quantity = 3
	check(dd, 3, false)
	check(tank, 3, false)
	// The UPDATE succeeds but the DELETE cannot match. Neither may commit.
	queue(dd)
	queue(heal)
	heal.user, tank.user = tank.user, heal.user
	err := b.flush(ctx, g, 0)
	heal.user, tank.user = tank.user, heal.user
	if err == nil {
		t.Fatal("invalid last potion owner accepted")
	}
	check(dd, 3, false)
	check(heal, 1, false)
	queue(dd)
	queue(heal)
	must(b.flush(ctx, g, 0))
	must(b.flush(ctx, g, 0))
	check(dd, 2, true)
	check(heal, 0, true)
	t.Log("duplicate and stale quantities rejected, mixed UPDATE/DELETE rollback and commit verified")
	kill := func(s *play) *npc {
		t.Helper()
		n := &npc{data: &npcData{Type: "Monster", Level: 1}, point: position(s.selected), hp: 10, maxHP: 10, respawn: time.Hour}
		n.data.Reward.XP, n.data.Reward.SP = 100, 10
		s.writes = b
		must(s.land(n, now, 10))
		s.writes = nil
		if !n.resolving || n.hp != 10 {
			t.Fatal("premature kill")
		}
		return n
	}
	balance := func(s *play, xp int64, sp int32) {
		t.Helper()
		rows, e := g.q.InterludeCharacters(ctx, s.user)
		must(e)
		if len(rows) != 1 || rows[0].Xp != xp || rows[0].Sp != sp {
			t.Fatal("SQL balance mismatch", s.user, rows)
		}
		p := s.actor.progress.Load()
		if (xp == 0 && p != nil) || (xp > 0 && (p == nil || p.Xp != xp || p.Sp != sp)) {
			t.Fatal("published balance mismatch", s.user, p)
		}
	}
	first, second := kill(dd), kill(tank)
	tank.actor.owner = heal.user
	err = b.flush(ctx, g, 0)
	tank.actor.owner = tank.user
	if err == nil {
		t.Fatal("wrong reward owner accepted")
	}
	for _, n := range []*npc{first, second} {
		if n.resolving || n.hp != 10 || !n.revive.IsZero() || len(n.damage) != 0 || len(n.hate) != 0 {
			t.Fatal("kill retained after rollback")
		}
	}
	balance(dd, 0, 0)
	balance(tank, 0, 0)
	kills := []*npc{kill(dd), kill(dd), kill(tank)}
	must(b.flush(ctx, g, 0))
	must(b.flush(ctx, g, 0))
	for _, n := range kills {
		if n.resolving || n.hp != 0 || n.revive.IsZero() {
			t.Fatal("unsettled kill")
		}
	}
	balance(dd, 200, 20)
	balance(tank, 100, 10)
	t.Log("invalid recipient rolled back, three kills settled once for two recipients")
	// Two piles for one owner and a second owner must commit as one batch.
	g.defs[57] = itemDef{slot: -1, stackable: true}
	g.ground.items = map[int32]*pile{}
	for i, s := range []*play{dd, dd, tank} {
		s.cell = cellID(position(s.selected))
		id := int32(900000 + i)
		v := &pile{id: id, point: position(s.selected), item: 57, count: 7, owner: s.actor.id, at: now, duration: time.Minute}
		g.ground.items[id] = v
	}
	claim := func() {
		w.indexDrops(now)
		if len(dd.seen) != 2 || len(tank.seen) != 1 || len(heal.seen) != 0 {
			t.Fatal("owner visibility")
		}
		for _, s := range []*play{dd, tank} {
			s.writes = b
			for id := range s.seen {
				must(s.pick(id, now))
			}
			s.writes = nil
		}
	}
	claim()
	rollbackKill := kill(dd)
	b.at = now.Add(time.Minute)
	queue(dd)
	if len(b.potions) != 1 {
		t.Fatal("missing potion debit")
	}
	tank.user = heal.user
	err = b.flush(ctx, g, 0)
	tank.user = tank.actor.owner
	if rollbackKill.hp != 10 || rollbackKill.resolving || len(b.pickups) != 0 || len(b.potions) != 0 {
		t.Fatal("mixed batch not rolled back")
	}
	balance(dd, 200, 20)
	check(dd, 2, true)
	if err == nil || dd.count(57) != 0 || len(g.ground.items) != 3 {
		t.Fatal("partial pickup")
	}
	claim()
	committedKill := kill(dd)
	queue(dd)
	must(b.flush(ctx, g, 0))
	if committedKill.hp != 0 || dd.count(1060) != 1 {
		t.Fatal("mixed batch not published")
	}
	balance(dd, 300, 30)
	must(b.flush(ctx, g, 0))
	if dd.count(57) != 14 || tank.count(57) != 7 || len(g.ground.items) != 0 {
		t.Fatal("lost or duplicated adena")
	}
	t.Log("wrong owner rolled back, three piles collected once")
	// Exercise the non-batched game path with both possible COMMIT outcomes.
	cfg, err := pgx.ParseConfig(os.Getenv("TEST_BOT_WRITES_DB"))
	must(err)
	n := &npc{data: &npcData{Type: "Monster", Level: 1}, point: position(dd.selected), hp: 10, maxHP: 10, respawn: time.Hour}
	n.data.Reward.XP, n.data.Reward.SP = 100, 10
	n.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Min: 7, Max: 7, Chance: 100}}}}
	for _, abort := range []bool{true, false} {
		masked := sql.OpenDB(lostReply{Connector: stdlib.GetConnector(*cfg), abort: abort})
		g.db = masked
		err = dd.land(n, now, 10)
		g.db = db
		must(masked.Close())
		if abort {
			if err == nil || n.hp != 10 || n.resolving || len(g.ground.items) != 0 {
				t.Fatal("uncommitted drops")
			}
			balance(dd, 300, 30)
			continue
		}
		must(err)
		must(dd.land(n, now, 10))
		balance(dd, 400, 40)
		if n.hp != 0 || len(g.ground.items) != 1 {
			t.Fatal("lost kill")
		}
	}
	rows, err := g.q.LoadVisibleLoot(ctx)
	must(err)
	if len(rows) != 1 {
		t.Fatal("snapshot count", len(rows))
	}
	t.Log("synchronous kill lost reply, rollback and committed retry verified")

	def := g.defs[1060]
	def.price, def.stackable = 7, true
	g.defs[1060] = def
	w.supply.enabled = true
	// A stale recipient stack fails after the payer was debited.
	dd.findItem(1060).ObjectID = -1
	if w.resupply(ctx) == nil {
		t.Fatal("invalid potion stack accepted")
	}
	must(dd.loadBags(ctx))
	if dd.count(57) != 14 || dd.count(1060) != 1 || w.supply.bought != 0 {
		t.Fatal("partial purchase")
	}
	dd.pending = []impact{{}}
	w.supply.cursor = 0
	before := tank.count(1060)
	must(w.resupply(ctx))
	dd.pending = nil
	if dd.count(57) != 0 || tank.count(57) != 7 || tank.count(1060) != before+2 || w.supply.sponsored != 1 || w.supply.spent != 14 {
		t.Fatal("party purchase mismatch")
	}
	w.supply.cursor = 0
	p := &w.parties[0]
	p.focus = &npc{}
	must(w.resupply(ctx))
	if w.supply.bought != 2 {
		t.Fatal("resupplied in combat")
	}
	t.Log("stale purchase rolled back, sponsor paid once, active fight skipped")
}

func TestExpiredLocalAdena(t *testing.T) {
	now := time.Unix(100, 0)
	g := new(Game)
	g.ground.items = map[int32]*pile{
		1: {item: 57, count: 7, at: now, duration: time.Minute},
		2: {item: 57, count: 14, at: now, duration: time.Minute, claimed: true},
		3: {item: 1060, count: 1, at: now, duration: time.Minute},
	}
	w := localWorld{game: g}
	w.indexDrops(now)
	if w.expiredAdena != 0 {
		t.Fatal("live loot counted as expired")
	}
	for range 2 {
		w.indexDrops(now.Add(time.Minute))
	}
	if w.expiredAdena != 7 || len(g.ground.items) != 1 || g.ground.items[2] == nil {
		t.Fatal("expiry must exclude reserved drops and non-currency items")
	}
}
