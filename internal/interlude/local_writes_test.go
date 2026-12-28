//go:build localdev && botworldtest

package interlude

import (
	"encoding/json"
	"testing"
	"time"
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
	if b.flushPotions(ctx, g) == nil {
		t.Fatal("duplicate accepted")
	}
	check(dd, 3, false)
	// A stale stack must roll back valid debits in the same batch.
	queue(dd)
	queue(tank)
	tank.bag()[0].Quantity = 2
	if b.flushPotions(ctx, g) == nil {
		t.Fatal("stale stack accepted")
	}
	tank.bag()[0].Quantity = 3
	check(dd, 3, false)
	check(tank, 3, false)
	// The UPDATE succeeds but the DELETE cannot match. Neither may commit.
	queue(dd)
	queue(heal)
	heal.user, tank.user = tank.user, heal.user
	err := b.flushPotions(ctx, g)
	heal.user, tank.user = tank.user, heal.user
	if err == nil {
		t.Fatal("invalid last potion owner accepted")
	}
	check(dd, 3, false)
	check(heal, 1, false)
	queue(dd)
	queue(heal)
	must(b.flushPotions(ctx, g))
	must(b.flushPotions(ctx, g))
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
	err = b.flushRewards(ctx, g)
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
	must(b.flushRewards(ctx, g))
	must(b.flushRewards(ctx, g))
	for _, n := range kills {
		if n.resolving || n.hp != 0 || n.revive.IsZero() {
			t.Fatal("unsettled kill")
		}
	}
	balance(dd, 200, 20)
	balance(tank, 100, 10)
	t.Log("invalid recipient rolled back, three kills settled once for two recipients")
}
