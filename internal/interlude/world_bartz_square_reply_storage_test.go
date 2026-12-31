package interlude

import (
	"os"
	"testing"
	"time"
)

func testBartzReplyStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_SQUARE", "1")
	t.Setenv("L2SOLO_BARTZ_REPLY", "1")
	testBartzSquareStorage(t, g)
}

func replyShopStorage(t *testing.T, w *worldTrio, s, p *play, until time.Time) *play {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const user = "w1_starter_6"
	exec := logisticsSQL(t, w)
	exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
	at := position(s.selected)
	var id int32
	must(w.g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,'Supplier',0,0,0,0,0,$2,$3,$4) RETURNING object_id`, user, at.x-270, at.y, at.z).Scan(&id))
	exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1835,3150)", id)
	b := &play{ctx: ctx, game: w.g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(b.list(ctx))
	must(b.process(ctx, packet{13}.ints(0)))
	must(b.process(ctx, packet{3}))
	b.publishPeer()
	syncPlayers(t, p, s, b)
	w.members = append(w.members, b)
	w.parties = append(w.parties, &huntingParty{members: []*play{b}})
	must(w.market(until.Add(-time.Second)))
	if b.store == nil || b.store.mode != 1 || len(b.store.lines) != 1 || b.store.lines[0].item != 1835 ||
		b.store.lines[0].qty != 100 || b.store.lines[0].price != 2 {
		t.Fatal("missing CT0 ask", b.store)
	}
	return b
}

func checkReplyStorage(t *testing.T, w *worldTrio, a, b, p *play, now time.Time) {
	t.Helper()
	board := &w.giranStalls.square
	if q := board.reply; q == nil || q.author != a.actor || q.merchant != b.actor || !q.heard[p.actor] {
		t.Fatal("not scheduled", q)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	menu := b.store
	for delta := time.Duration(0); delta < squareReplyDelay; delta += 500 * time.Millisecond {
		at := now.Add(delta)
		if delta > 0 {
			must(w.market(at))
		}
		if board.reply == nil {
			t.Fatal("lost waiting state", delta)
		}
		must(w.partyTick(at))
	}
	checkSaleInbox(t, p, b, "")
	must(w.market(now.Add(squareReplyDelay)))
	checkSaleInbox(t, p, b, "[Бот] Seller, у меня SS NG, 100 шт. по 2 адены.")
	if os.Getenv("TEST_TRIO_PURCHASE") == "1" {
		checkPurchaseStorage(t, w, a, b, p, now.Add(squareReplyDelay))
		return
	}
	must(w.market(now.Add(15 * time.Second)))
	checkSaleInbox(t, p, b, "")
	must(b.loadBags(t.Context()))
	var rows int
	must(w.g.db.QueryRowContext(t.Context(), "SELECT count(*) FROM bot_market_prices WHERE actor=$1", b.actor.id).Scan(&rows))
	if board.reply != nil || b.store != menu || b.count(1835) != 3150 || b.count(57) != 0 || rows != 0 || w.peerTrade.pending != nil ||
		a.waitSquareReply(w.parties[0], now.Add(15*time.Second)) {
		t.Fatal("unexpected transaction or hold")
	}
	t.Log("SquareReply: local question, hunt ticks, actual asking price after 9500ms, no settlement")
}
