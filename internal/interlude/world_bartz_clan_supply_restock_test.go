package interlude

import (
	"testing"
	"time"
)

func TestBartzClanRestockBudget(t *testing.T) {
	_, m, stored := clanLedgerFixture(t)
	m.restock = true
	b := m.mate
	b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 1060, 814, 100), peerPiece(b, 1835, 815, 500))
	potion, shot := b.bag()[2], b.bag()[3]
	for _, tc := range []struct {
		stock, quantity, want int32
		demand                int64
	}{
		{10, 100, 20, 20}, {10, 61, 1, 20}, {10, 60, 0, 20}, {20, 90, 0, 10}, {20, 90, 10, 20}, {25, 90, 5, 999}, {30, 90, 0, 999}, {1, 90, 0, 0},
	} {
		stored[0].Quantity = tc.stock
		potion.Quantity = tc.quantity
		b.bag()[2] = potion
		if got := m.restockAmount(potion, stored, tc.demand); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	stored[1].Quantity = 53
	if got := m.restockAmount(shot, stored, 100); got != 96 {
		t.Fatal("charge rounding", got)
	}
	b.bag()[0].Quantity = 18029
	if got := m.restockAmount(shot, stored, 100); got != 0 {
		t.Fatal("living allowance", got)
	}
	b.bag()[0].Quantity = 50000
	b.bag()[3].Quantity = 300
	if got := m.restockAmount(b.bag()[3], nil, 100); got != 0 {
		t.Fatal("personal stock", got)
	}
	if got := m.restockAmount(shot, nil, 100); got != 0 {
		t.Fatal("stale quote", got)
	}
}

func TestBartzClanRestockGuards(t *testing.T) {
	w, m, _ := clanLedgerFixture(t)
	b := m.mate
	m.restock, m.visitor, m.action = true, b, "DepositC"
	t.Setenv(clanRestockFlag, "1")
	if ok, err := b.bartzWarehouseMenu(m.keeper, m.action, m.now); err != nil || !ok || !m.ready(w) {
		t.Fatal("keeper", err)
	}
	for _, flag := range []string{clanRestockFlag, clanSupplyFlag, clanLedgerFlag} {
		t.Setenv(flag, "")
		if m.ready(w) {
			t.Fatal(flag)
		}
		t.Setenv(flag, "1")
	}
	b.actor.clan.rank = 0
	if m.ready(w) {
		t.Fatal("no access")
	}
	b.actor.clan.rank = 1
	m.action = "WithdrawC"
	if m.ready(w) {
		t.Fatal("withdraw as deposit")
	}
	m.action = "DepositC"
	m.party.members[2].worldBot = false
	if m.ready(w) {
		t.Fatal("player")
	}
}

// TEST_TRIO_RESTOCK is dispatched only by the disposable trio database test.
func testClanRestockStorage(t *testing.T, w *worldTrio, guest *play, n *npc, now time.Time) {
	t.Helper()
	t.Setenv(clanLedgerFlag, "1")
	t.Setenv(clanRestockFlag, "1")
	p := w.parties[0]
	l, b, c := p.members[0], p.members[1], p.members[2]
	c.visible = map[int32]*npc{n.id: n}
	ctx := t.Context()
	exec := logisticsSQL(t, w)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000)", c.actor.id)
	exec("UPDATE interlude_items SET quantity=100 WHERE character_id=$1 AND item_id=1060", c.actor.id)
	exec("INSERT INTO interlude_warehouse_items(clan_id,item_id,quantity) VALUES ($1,1060,30),($1,57,200000)", l.actor.id)
	reload := func() {
		t.Helper()
		w.clanPlans = bartzClanPlans{}
		w.peerTrade.bought = nil
		for _, s := range p.members {
			if err := s.loadBags(ctx); err != nil {
				t.Fatal(err)
			}
			s.publishPeer()
		}
		for _, s := range p.members {
			if err := s.syncPeers(); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(stock, wallet, own int32) {
		t.Helper()
		var potions, coins, cash, held int32
		err := w.g.db.QueryRowContext(ctx, `SELECT
 (SELECT quantity FROM interlude_warehouse_items WHERE clan_id=$1 AND item_id=1060),
 (SELECT quantity FROM interlude_warehouse_items WHERE clan_id=$1 AND item_id=57),
 (SELECT quantity FROM interlude_items WHERE character_id=$2 AND item_id=57),
 (SELECT quantity FROM interlude_items WHERE character_id=$2 AND item_id=1060)`, l.actor.id, c.actor.id).Scan(&potions, &coins, &cash, &held)
		if err != nil || potions != stock || coins != 200000 || cash != wallet || held != own || c.count(57) != wallet || c.count(1060) != own || l.count(57) != 2418000 {
			t.Fatal("restock balance", err, potions, coins, cash, held)
		}
	}
	tick := func(delay time.Duration, want *huntingParty, fail bool) {
		t.Helper()
		now = now.Add(delay)
		if got, err := w.tryBartzClanRestock(now); got != want || (err != nil) != fail {
			t.Fatal("restock tick", got == p, err)
		}
	}
	reload()
	tick(0, nil, false)
	if got, err := w.tryBartzClanSupply(now); got != p || err != nil || b.count(1060) != 20 {
		t.Fatal("real issue", err, b.count(1060))
	}
	check(10, 50000, 100)
	tick(time.Minute, nil, false)
	check(10, 50000, 100)
	reload()
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$2)", guest.actor.id, l.actor.id)
	tick(30*time.Minute, nil, false)
	check(10, 50000, 100)
	exec("DELETE FROM interlude_members WHERE member=$1 AND clan=$2", guest.actor.id, l.actor.id)
	exec("ALTER TABLE interlude_warehouse_items ADD CONSTRAINT test_restock CHECK(item_id<>1060 OR quantity<=10)")
	tick(time.Minute, nil, true)
	check(10, 50000, 100)
	exec("ALTER TABLE interlude_warehouse_items DROP CONSTRAINT test_restock")
	tick(time.Minute, p, false)
	check(30, 49970, 80)
	reload()
	tick(time.Minute, nil, false)
	check(30, 49970, 80)
	// A second real issue to C now leaves B as a possible donor. B's
	// original issue stack must not be recycled even after a later top-up.
	exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=1060", c.actor.id)
	exec("UPDATE interlude_items SET quantity=100 WHERE character_id=$1 AND item_id=1060", b.actor.id)
	reload()
	if got, err := w.tryBartzClanSupply(now); got != p || err != nil || c.count(1060) != 20 {
		t.Fatal("second issue", err, c.count(1060))
	}
	reload()
	tick(31*time.Minute, nil, false)
	check(10, 49970, 20)
	if b.count(1060) != 100 || b.count(57) != 50000 {
		t.Fatal("recycled an issue")
	}
	t.Log("restock: settled issue, mixed roster rejection, rollback, fee, deficit cap, and exclusion of issued stacks verified")
}
