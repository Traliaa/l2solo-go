package interlude

import (
	"os"
	"testing"
	"time"
)

func testBartzStreetStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_GIRAN_TRAVEL", "1")
	t.Setenv("TEST_TRIO_TRANSFER", "")
	t.Setenv("TEST_TRIO_FREE_GATE", "")
	t.Setenv("L2SOLO_BARTZ_STREET", "1")
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_SQUARE", "")
	testBartzPeerStorage(t, g)
}

func checkStreetStorage(t *testing.T, w *worldTrio) {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	shop := w.members[0]
	menu := shop.store
	exec := logisticsSQL(t, w)
	const user = "w1_starter_6"
	exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
	at := position(shop.selected)
	at.y += 460
	var id int32
	must(w.g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,'Walker',0,0,0,0,0,$2,$3,$4) RETURNING object_id`, user, at.x, at.y, at.z).Scan(&id))
	exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	s := &play{ctx: ctx, game: w.g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(s.list(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	defer s.leave()
	s.publishPeer()
	syncPlayers(t, s, shop)
	const observer = "street_observer"
	exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", observer)
	var pid int32
	must(w.g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,'Visitor',0,0,0,0,0,$2,$3,$4) RETURNING object_id`, observer, at.x+250, at.y, at.z).Scan(&pid))
	exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", pid)
	h := &play{ctx: ctx, game: w.g, user: observer, stream: &stream{Conn: &packetSink{}}}
	must(h.list(ctx))
	must(h.process(ctx, packet{13}.ints(0)))
	must(h.process(ctx, packet{3}))
	defer h.leave()
	h.publishPeer()
	syncPlayers(t, h, s, shop)
	var other *play
	if os.Getenv("TEST_TRIO_THREAD") == "1" {
		other = threadListener(t, w, s, h)
		defer other.leave()
	}
	w.members = append(w.members, s)
	w.parties = append(w.parties, &huntingParty{members: []*play{s}})
	now := w.giranStalls.active[shop].Add(-50 * time.Second)
	must(w.market(now))
	plan := s.bazaar.street
	if plan == nil || plan.lot.shop != shop || plan.origin != at {
		t.Fatal("missing street walk", at, position(shop.selected), plan)
	}
	previous := at
	must(h.say(packet{}.text("Walker, где лавки?").ints(0)))
	paused := 0
	for i := 0; i < 140 && s.bazaar.street != nil; i++ {
		must(w.partyTick(now))
		if i == 4 {
			checkSaleInbox(t, h, s, "")
		}
		if i == 6 {
			checkSaleInbox(t, h, s, "[Бот] Visitor, рынок на площади Гирана. Сейчас торгует Seller.")
		}
		if other != nil {
			checkThreadStep(t, i, s, h, other, plan)
		}
		here := position(s.selected)
		if distance3(here, previous) > 100 {
			t.Fatal("jump", previous, here)
		}
		previous = here
		if !plan.pause.IsZero() && now.Before(plan.pause) && distance3(here, plan.goal) <= 5 {
			paused++
		}
		now = now.Add(200 * time.Millisecond)
		must(w.market(now))
	}
	if s.bazaar.street != nil || !plan.returning || paused < 18 || distance3(position(s.selected), at) > 5 || shop.store != menu || w.peerTrade.pending != nil {
		t.Fatal("street cycle", plan.returning, paused, position(s.selected), at)
	}
	must(s.loadBags(ctx))
	if other != nil && (plan.thread != nil || plan.pause.IsZero() || len(other.inbox) != 0) {
		t.Fatal("thread still active")
	}
	checkSaleInbox(t, h, s, "")
	must(shop.loadBags(ctx))
	var rows int
	must(w.g.db.QueryRowContext(ctx, "SELECT count(*) FROM bot_market_prices WHERE actor IN ($1,$2)", id, shop.actor.id).Scan(&rows))
	if rows != 0 || len(s.bag()) != 0 || shop.count(57) != 49000 || shop.count(1060) != 80 {
		t.Fatal("unexpected transaction", rows, s.bag(), shop.count(57), shop.count(1060))
	}
	t.Log("Street: paid merchant trip, pedestrian approach, window pause and departure without a trade")
}
