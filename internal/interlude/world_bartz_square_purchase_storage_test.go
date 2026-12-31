package interlude

import (
	"testing"
	"time"
)

func testBartzPurchaseStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_REPLY", "1")
	t.Setenv("L2SOLO_BARTZ_PURCHASE", "1")
	testBartzReplyStorage(t, g)
}

func checkPurchaseStorage(t *testing.T, w *worldTrio, a, b, p *play, at time.Time) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	board := &w.giranStalls.square
	start := position(a.selected)
	if board.purchase == nil || len(a.move.path) == 0 || a.nearPrivate(b.actor, b.store) || a.count(57) != 49000 || a.count(1835) != 0 {
		t.Fatal("missing approach", start)
	}
	for i := 0; i < 36 && board.purchase != nil; i++ {
		at = at.Add(500 * time.Millisecond)
		must(w.partyTick(at))
		must(w.market(at))
	}
	if position(a.selected) == start || distance3(position(a.selected), position(b.selected)) > 150 || board.purchase != nil {
		t.Fatal("bot did not approach", position(a.selected))
	}
	deadline := time.Now().Add(4 * time.Second)
	for w.peerTrade.pending != nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		must(w.market(at))
	}
	if w.peerTrade.pending != nil {
		t.Fatal("purchase not settled")
	}
	check := func() {
		t.Helper()
		if a.count(57) != 48800 || a.count(1835) != 100 || a.count(1060) != 80 || b.count(57) != 200 || b.count(1835) != 3050 || b.store != nil || p.count(57) != 0 || p.count(1060) != 12 || p.count(1835) != 0 {
			t.Fatal("wrong balances", a.count(57), a.count(1835), b.count(57), b.count(1835), b.store)
		}
	}
	check()
	must(w.market(at.Add(time.Second)))
	for _, s := range []*play{a, b, p} {
		must(s.loadBags(t.Context()))
	}
	check()
	var rows, units, spent int
	must(w.g.db.QueryRowContext(t.Context(), "SELECT count(*),coalesce(sum(quantity),0),coalesce(sum(quantity*unit_price),0) FROM bot_market_prices WHERE actor=$1 AND product=1835 AND kind='ask'", b.actor.id).Scan(&rows, &units, &spent))
	if rows != 1 || units != 100 || spent != 200 {
		t.Fatal("history", rows, units, spent)
	}
	t.Log("SquarePurchase: question, reply, walk, single paid 100 x 2 sale, reload of all three bags")
}
