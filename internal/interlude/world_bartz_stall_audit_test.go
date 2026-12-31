package interlude

import (
	"context"
	"fmt"
	"maps"
	"math"
	"testing"
	"time"
)

func TestBartzStallAuditGate(t *testing.T) {
	w, s, p := stallWorld(t, 80)
	t.Setenv("L2SOLO_BARTZ_STALL_AUDIT", "")
	if err := w.market(time.Now()); err != nil || s.stallAuditEnabled() {
		t.Fatal("default audit", err)
	}
	t.Setenv("L2SOLO_BARTZ_STALL_AUDIT", "1")
	if !s.stallAuditEnabled() || p.stallAuditEnabled() {
		t.Fatal("world bot only")
	}
	s.qaPilot = true
	if s.stallAuditEnabled() {
		t.Fatal("QA")
	}
	s.qaPilot = false
	w.g.server.ID = 2
	if s.stallAuditEnabled() {
		t.Fatal("different world")
	}
	w.g.server.ID = 1
	t.Setenv("L2SOLO_BARTZ_STALLS", "")
	if s.stallAuditEnabled() {
		t.Fatal("stalls disabled")
	}
}

func TestBartzStallAuditDeltas(t *testing.T) {
	item := func(id, enchant, qty int32) held {
		var h held
		h.ItemID, h.EnchantLevel, h.Quantity = id, enchant, qty
		return h
	}
	seller := bag{item(6105, 2, 1), item(6105, 2, 1), item(6105, 3, 1), item(1060, 0, 10)}
	buyer := bag{item(57, 0, 54)}
	goods := []goodsLine{{item: 6105, enchant: 2, qty: 1, price: 9}, {item: 6105, enchant: 3, qty: 1, price: 13}, {item: 1060, qty: 4, price: 8}}
	pay := []goodsLine{{item: 57, qty: 54}}
	var audit stallAudit
	if err := audit.expect(seller, buyer, goods, pay); err != nil {
		t.Fatal(err)
	}
	out := bag{item(6105, 2, 1), item(1060, 0, 6), item(57, 0, 54)}
	in := bag{item(6105, 2, 1), item(6105, 3, 1), item(1060, 0, 4)}
	if !audit.matches(out, in) {
		t.Fatal("legitimate exchange")
	}
	for _, h := range []*held{&out[1], &out[2], &in[2]} {
		h.Quantity--
		if audit.matches(out, in) {
			t.Fatal("missing debit or credit", h.ItemID)
		}
		h.Quantity++
	}
	if audit.matches(out, append(in, item(57, 0, 1))) {
		t.Fatal("payer retained extra adena")
	}
	in[1].EnchantLevel = 2
	if audit.matches(out, in) {
		t.Fatal("wrong enchant")
	}
	for _, bad := range [][]goodsLine{nil, {{item: 57, qty: 55}}, {{item: 57, qty: 53}}, {{item: 57, qty: 54}, {item: 57, qty: 1}}, {{item: 1060, qty: 54}}} {
		if audit.expect(seller, buyer, goods, bad) == nil {
			t.Fatal("payment", bad)
		}
	}
	for _, bad := range [][]goodsLine{nil, {{item: 57, qty: 1, price: 54}}, {{item: 1060, qty: 0, price: 1}}, {{item: 1060, qty: 1, price: -1}}, {{item: 1060, qty: 2, price: math.MaxInt32}}, {{item: 1060, qty: 1, price: math.MaxInt32}, {item: 1060, qty: 1, price: 55}}, {{item: 1060, qty: 27, price: 2}}} {
		if audit.expect(seller, buyer, bad, pay) == nil {
			t.Fatal("goods", bad)
		}
	}
}

// Only called from the disposable TestWorldOneTrio cluster. A sequence
// survives rollback, proving the debit ran and was not silently retried.
func testStallAuditRollback(t *testing.T, w *worldTrio, bot, customer *play, bid bool, order func(int32, int32)) {
	t.Helper()
	db, ctx := w.g.db, t.Context()
	install := func(create, drop string) func() {
		t.Helper()
		if _, err := db.ExecContext(ctx, create); err != nil {
			t.Fatal(err)
		}
		return func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if _, err := db.ExecContext(cleanup, drop); err != nil {
				t.Error(err)
			}
		}
	}
	payer, unit := customer.actor.id, int32(9)
	if bid {
		payer, unit = bot.actor.id, 8
	}
	defer install("CREATE SEQUENCE test_stall_fault", "DROP SEQUENCE test_stall_fault")()
	defer install(`CREATE FUNCTION test_stall_corrupt() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
 IF OLD.item_id=57 AND OLD.character_id=TG_ARGV[0]::integer AND NEW.quantity < OLD.quantity THEN
 PERFORM nextval('test_stall_fault');
 NEW.quantity := NEW.quantity-1;
 END IF;
 RETURN NEW;
 END; $$`, "DROP FUNCTION test_stall_corrupt()")()
	defer install(fmt.Sprintf(`CREATE TRIGGER test_stall_debit BEFORE UPDATE OF quantity ON interlude_items
 FOR EACH ROW EXECUTE FUNCTION test_stall_corrupt('%d')`, payer), "DROP TRIGGER test_stall_debit ON interlude_items")()
	quote := bot.store
	before := countStallAssets(bot.bag())
	other := countStallAssets(customer.bag())
	order(4, unit)
	var calls, rows int
	var called bool
	if err := db.QueryRowContext(ctx, `SELECT last_value,is_called,(SELECT count(*) FROM bot_market_prices WHERE actor=$1) FROM test_stall_fault`, bot.actor.id).Scan(&calls, &called, &rows); err != nil {
		t.Fatal(err)
	}
	if !called || calls != 1 || rows != 0 || bot.store != quote || quote.lines[0].qty != 10 || w.peerTrade.pending != nil {
		t.Fatal("fault injection", called, calls, rows, bot.store)
	}
	for p, want := range map[*play]stallTotals{bot: before, customer: other} {
		if !maps.Equal(countStallAssets(p.bag()), want) {
			t.Fatal("published partial payment", p.actor.id)
		}
		if err := p.loadBags(ctx); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(countStallAssets(p.bag()), want) {
			t.Fatal("committed partial payment", p.actor.id)
		}
	}
	t.Log("single corrupted adena debit rolled back with original offer and both bags intact")
}
