package interlude

import (
	"os"
	"testing"
	"time"
)

func testBartzSquareStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_GIRAN_TRAVEL", "1")
	t.Setenv("TEST_TRIO_TRANSFER", "")
	t.Setenv("TEST_TRIO_FREE_GATE", "")
	for _, flag := range []string{"CHAT", "SHOTS", "SQUARE"} {
		t.Setenv("L2SOLO_BARTZ_"+flag, "1")
	}
	testBartzPeerStorage(t, g)
}

func testSquareDelivery(t *testing.T, w *worldTrio, s *play) {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Only the observer starts in Giran. The merchant walked, paid the
	// gatekeeper and opened a real store in testGiranJourney above.
	const user = "square_observer"
	exec := logisticsSQL(t, w)
	exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
	var id int32
	at := position(s.selected)
	must(w.g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
	VALUES ($1,0,'Visitor',0,0,0,0,0,$2,$3,$4) RETURNING object_id`, user, at.x+120, at.y, at.z).Scan(&id))
	exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1060,12)", id)
	p := &play{ctx: ctx, game: w.g, user: user, stream: &stream{Conn: &packetSink{}}}
	must(p.list(ctx))
	must(p.process(ctx, packet{13}.ints(0)))
	must(p.process(ctx, packet{3}))
	defer p.leave()
	p.publishPeer()
	syncPlayers(t, p, s)
	now := w.giranStalls.active[s]
	if now.IsZero() {
		t.Fatal("missing natural shift end")
	}
	var seller *play
	if os.Getenv("TEST_TRIO_REPLY") == "1" {
		seller = replyShopStorage(t, w, s, p, now)
		defer seller.leave()
	}
	tick := func(at time.Time) { t.Helper(); must(w.market(at)) }
	check := func() {
		t.Helper()
		must(s.loadBags(ctx))
		must(p.loadBags(ctx))
		var rows int
		must(w.g.db.QueryRowContext(ctx, "SELECT count(*) FROM bot_market_prices WHERE actor=$1", s.actor.id).Scan(&rows))
		if rows != 0 || s.count(57) != 49000 || s.count(1060) != 80 || s.count(1835) != 0 || s.shotPouch().preferred != 1835 || p.count(57) != 0 || p.count(1060) != 12 ||
			w.peerTrade.pending != nil || p.viewedStore != nil {
			t.Fatal("square changed inventory, demand or store", rows)
		}
	}
	check()
	tick(now.Add(-time.Millisecond))
	checkSaleInbox(t, p, s, "")
	tick(now)
	if s.store != nil || s.sitting {
		t.Fatal("stall still active")
	}
	checkSaleInbox(t, p, s, "[Бот] Почём SS NG в Гиране? Нужно 2450 шт.")
	if seller != nil {
		checkReplyStorage(t, w, s, seller, p, now)
		if os.Getenv("TEST_TRIO_PURCHASE") == "1" {
			return
		}
	}
	check()
	must(p.say(packet{}.text("не показывай объявления площади").ints(2).text(s.actor.name)))
	must(s.socialTick())
	if l := w.giranStalls.square.listeners[p.actor]; l == nil || !l.muted {
		t.Fatal("missing session preference")
	}
	for len(p.inbox) > 0 {
		<-p.inbox
	}
	check()
	t.Log("PublicSquare: paid journey, natural stall closure, local question, private opt-out, balances unchanged")
}
