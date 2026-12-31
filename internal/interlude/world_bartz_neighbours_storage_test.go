package interlude

import (
	"fmt"
	"testing"
	"time"
)

func testBartzNeighboursStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_STALLS", "1")
	t.Setenv("TEST_TRIO_BID", "")
	neighbourFlags(t)
	testBartzPeerStorage(t, g)
}

func testNeighbourPrices(t *testing.T, w *worldTrio, s, p *play) {
	t.Helper()
	g, ctx := w.g, t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := logisticsSQL(t, w)
	const owner = "w1_starter_6"
	exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", owner)
	var id int32
	must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,'Trader',0,0,0,0,0,81700,148600,-3464) RETURNING object_id`, owner).Scan(&id))
	exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1060,3),($1,57,50000)", id)
	b := &play{ctx: ctx, game: g, user: owner, worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(b.list(ctx))
	must(b.process(ctx, packet{13}.ints(0)))
	must(b.process(ctx, packet{3}))
	defer b.leave()
	b.publishPeer()
	syncPlayers(t, s, b, p)
	now := openNeighbourShops(t, w, s, b)
	check := func() {
		t.Helper()
		for _, a := range []*play{s, b, p} {
			must(a.loadBags(ctx))
		}
		var count int
		must(g.db.QueryRowContext(ctx, "SELECT count(*) FROM bot_market_prices WHERE actor IN ($1,$2)", s.actor.id, b.actor.id).Scan(&count))
		if count != 0 || s.count(57) != 0 || s.count(1060) != 80 || b.count(57) != 50000 || b.count(1060) != 3 ||
			p.count(57) != 50000 || p.count(1060) != 0 || w.peerTrade.pending != nil {
			t.Fatal("dialogue changed balances or history", count)
		}
	}
	must(w.market(now))
	d := &w.giranStalls.neighbours
	if d.pending == nil || d.pending.first.shop != s {
		t.Fatal("missing initial announcement")
	}
	obj := s.itemObject(1060)
	checkSaleInbox(t, p, s, fmt.Sprintf("[Бот] Продам зелье здоровья (лот %d), 10 шт. по 9 аден.", obj))
	check()
	// Same immutable replacement used by the CT0 competitive repricer.
	row := s.store.lines[0]
	row.price = 8
	must(s.privateRemainder([]goodsLine{row}))
	must(w.market(d.pending.after))
	checkSaleInbox(t, p, b, "")
	if d.pending != nil {
		t.Fatal("stale follow retained")
	}
	check()
	must(w.market(now.Add(181 * time.Second)))
	if d.pending == nil || d.pending.first.shop != b {
		t.Fatal("missing reverse quote")
	}
	checkSaleInbox(t, p, b, "[Бот] Куплю зелье здоровья, 10 шт. по 8 аден.")
	must(w.market(d.pending.after))
	checkSaleInbox(t, p, s, fmt.Sprintf("[Бот] Trader, продам зелье здоровья (лот %d), 10 шт. по 8 аден.", obj))
	check()
	t.Log("Neighbours: changed quote cancelled reply, reverse quote delivered, no payment or price history")
}
