package interlude

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// Only called from TestWorldOneTrio on a fresh local PostgreSQL cluster.
func testClanSupplyStorage(t *testing.T, w *worldTrio, guest *play, now time.Time) {
	t.Helper()
	ctx := t.Context()
	t.Setenv("L2SOLO_BARTZ_CLAN_SUPPLY", "1")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, err := w.g.db.ExecContext(ctx, q, args...); must(err) }
	p := w.parties[0]
	l, b, c := p.members[0], p.members[1], p.members[2]
	id := l.actor.id
	bartzMasterFixture(l)
	n := &npc{id: 810021, point: position(l.selected), data: &npcData{ID: 30140, Type: "Warehouse", pages: map[int]string{0: `<html><body><a action="bypass -h npc_%objectId%_WithdrawC">Withdraw</a><a action="bypass -h npc_%objectId%_DepositC">Deposit</a></body></html>`}}}
	n.y += 100
	l.visible[n.id] = n
	b.visible = map[int32]*npc{n.id: n}
	w.g.defs[1060] = itemDef{slot: -1, stackable: true, weight: 1, price: 10, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000),($2,1060,5)", b.actor.id, c.actor.id)
	if os.Getenv("TEST_TRIO_RESTOCK") == "1" {
		testClanRestockStorage(t, w, guest, n, now)
		return
	}
	if os.Getenv("TEST_TRIO_LEDGER") == "1" {
		testClanLedgerStorage(t, w, now)
		return
	}
	exec("INSERT INTO interlude_warehouse_items(clan_id,item_id,quantity) VALUES($1,1060,50)", id)
	for _, s := range p.members {
		must(s.loadBags(ctx))
		s.publishPeer()
	}
	for _, s := range p.members {
		must(s.syncPeers())
	}
	check := func(stock, wallet int32) {
		t.Helper()
		var a, x, y, z int32
		must(w.g.db.QueryRowContext(ctx, `SELECT (SELECT quantity FROM interlude_warehouse_items WHERE clan_id=$1 AND item_id=1060),
 (SELECT quantity FROM interlude_items WHERE character_id=$2 AND item_id=57),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE character_id=$2 AND item_id=1060),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE item_id=1060)`, id, b.actor.id).Scan(&a, &x, &y, &z))
		if a != stock || x != wallet || y != 50-stock || z+a != 55 || b.count(1060) != y || b.count(57) != wallet || l.count(57) != 2418000 || l.count(1060) != 0 {
			t.Fatal("supply balance", a, x, y, z, b.count(1060), b.count(57))
		}
	}
	attempt := func(delay time.Duration, expected *huntingParty, fail bool) {
		t.Helper()
		now = now.Add(delay)
		got, err := w.tryBartzClanSupply(now)
		if (err != nil) != fail || got != expected {
			t.Fatal("supply result", got == p, err)
		}
	}
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$2)", guest.actor.id, id)
	attempt(0, nil, false)
	check(50, 50000)
	exec("DELETE FROM interlude_members WHERE member=$1 AND clan=$2", guest.actor.id, id)
	// Reject the recipient write independently of the warehouse logic.
	exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT test_supply_out CHECK (character_id <> %d OR item_id <> 1060 OR quantity < 20)", b.actor.id))
	attempt(2*time.Minute, nil, true)
	check(50, 50000)
	exec("ALTER TABLE interlude_items DROP CONSTRAINT test_supply_out")
	attempt(2*time.Minute, p, false)
	check(30, 50000)
	attempt(time.Second, nil, false)
	check(30, 50000)
	exec("ALTER TABLE interlude_warehouse_items ADD CONSTRAINT test_supply_back CHECK (item_id <> 1060 OR quantity <= 30)")
	attempt(5*time.Minute, nil, true)
	check(30, 50000)
	exec("ALTER TABLE interlude_warehouse_items DROP CONSTRAINT test_supply_back")
	attempt(2*time.Minute, p, false)
	check(40, 49970)
	attempt(2*time.Minute, nil, false)
	check(40, 49970)
	t.Log("mixed clan rejected, both rollbacks verified, issued 20, returned 10, fee 30, no repeat")
}

func seedGiranDemand(t *testing.T, w *worldTrio, side string) {
	t.Helper()
	ctx := t.Context()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := w.g.db.ExecContext(ctx, q, args...)
		if err != nil {
			t.Fatal(err)
		}
	}
	if side == "ask" {
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ('w1_starter_5','ordinary'),('w1_starter_6','ordinary')")
		exec(`INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ('w1_starter_5',0,'TraderA',0,0,0,0,0,82000,148600,-3464),('w1_starter_6',0,'TraderB',0,0,0,0,0,82000,148600,-3464)`)
	}
	exec(`INSERT INTO bot_market_prices(actor,kind,product,unit_price,quantity,rate)
 SELECT object_id,$1,1060,90,10,90 FROM interlude_characters WHERE owner_name IN ('w1_starter_4','w1_starter_5','w1_starter_6')`, side)
}

func waitGiranDemand(t *testing.T, w *worldTrio, now time.Time) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if err := w.market(now); err != nil {
			t.Fatal(err)
		}
		if w.peerTrade.history.loading == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("price history timeout")
}
