package interlude

import (
	"strings"
	"testing"
	"time"
)

func TestBartzLastOffer(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
	t.Setenv("L2SOLO_BARTZ_TOTALS", "1")
	for _, stock := range []int32{80, 3} {
		w, s, p := tradeTalkWorld(t, stock)
		ask := func(text, want string) {
			t.Helper()
			s.bartzReplyAfter = time.Time{}
			testTradeWhisper(t, w, s, p, time.Now(), text, want)
		}
		ask("почём хилки?", "осталось 10 шт.")
		ask("сколько за 3?", "3 шт.")
		q := s.tradeQuestions[0]
		if q.offer.row.qty != 3 || q.offer.mode != s.store.mode || q.offer.until.Sub(s.bartzReplyAfter) != 90*time.Second-1500*time.Millisecond {
			t.Fatal("terms", q.offer)
		}
		s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("да"))
		if len(p.inbox) != 0 {
			t.Fatal("cooldown")
		}
		if stock == 80 {
			ask("да беру", "Продаю 3 шт.")
		} else {
			ask("договорились", "Покупаю 3 шт.")
		}
		if q != s.tradeQuestions[0] || p.viewedStore != nil {
			t.Fatal("mutated quote")
		}
		l := s.store.lines[0]
		l.price++
		if err := s.privateRemainder([]goodsLine{l}); err != nil {
			t.Fatal(err)
		}
		ask("по рукам", "Цена изменилась")
		if s.tradeQuestions[0].offer.owner != nil {
			t.Fatal("old quote retained")
		}
	}
}

func TestBartzLastOfferLifetime(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
	w, s, p := tradeTalkWorld(t, 80)
	testTradeWhisper(t, w, s, p, time.Now(), "цена хилок", "осталось 10 шт.")
	before := s.tradeQuestions[0]
	ask := func(at time.Time, player *participant, key string) string {
		t.Helper()
		if !s.bartzTradeReply(botQuestion{at: at, bot: s.actor, player: player, text: key}, p.actor.id, p.actor.name) && len(p.inbox) > 0 {
			t.Fatal("unhandled packet")
		}
		if len(p.inbox) == 0 {
			return ""
		}
		msg := <-p.inbox
		_, rest := readText(msg[9:], 32)
		text, _ := readText(rest, 105)
		return text
	}
	deadline := before.offer.until
	if got := ask(deadline.Add(-3*time.Second), &participant{id: p.actor.id, name: p.actor.name}, "беру"); got != "" {
		t.Fatal("other session", got)
	}
	if got := ask(deadline.Add(-2*time.Second), p.actor, "да беру"); !strings.Contains(got, "итого 90") {
		t.Fatal(got)
	}
	if got := ask(deadline, p.actor, "согласен"); !strings.Contains(got, "истёк") {
		t.Fatal("expiry", got)
	}
	if got := ask(deadline.Add(2*time.Second), p.actor, "да"); got != "" {
		t.Fatal("repeated stale", got)
	}
	s.tradeQuestions[0] = before
	if got := ask(deadline.Add(4*time.Second), p.actor, "передумал"); !strings.Contains(got, "отбой") || s.tradeQuestions[0].player != nil {
		t.Fatal("cancel", got)
	}
	s.tradeQuestions[0] = before
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "")
	if got := ask(deadline.Add(6*time.Second), p.actor, "согласен"); got != "" {
		t.Fatal("disabled", got)
	}
	if err := s.closePrivate(); err != nil || s.tradeQuestions[0].offer.owner != nil {
		t.Fatal("close", err)
	}
}

func TestBartzLastOfferIdentity(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
	w, s, p := tradeTalkWorld(t, 80)
	now := time.Now()
	testTradeWhisper(t, w, s, p, now, "хилки есть?", "осталось 10 шт.")
	o := s.tradeQuestions[0].offer
	for _, change := range []func(*bartzLastOffer){
		func(q *bartzLastOffer) { q.row.object++ }, func(q *bartzLastOffer) { q.row.enchant++ },
		func(q *bartzLastOffer) { q.row.item++ }, func(q *bartzLastOffer) { q.owner = p.actor },
		func(q *bartzLastOffer) { q.mode = 3 }, func(q *bartzLastOffer) { q.inbox = make(chan goodsRequest) },
	} {
		q := o
		change(&q)
		if _, ok := s.confirmOffer(q, now); ok {
			t.Fatal("identity mismatch", q)
		}
	}
	s.findItem(1060).CharacterID++
	if _, ok := s.confirmOffer(o, now); ok {
		t.Fatal("wrong owner")
	}
	for _, key := range []string{"не беру", "да 3", "беру завтра", "окейно"} {
		if yes, _ := lastOfferIntent(key); yes {
			t.Fatal("partial match", key)
		}
	}
}

func testLastOfferStorage(t *testing.T, w *worldTrio, s, p *play) {
	t.Helper()
	for _, flag := range []string{"CHAT", "TRADETALK", "LAST_OFFER"} {
		t.Setenv("L2SOLO_BARTZ_"+flag, "1")
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	must(w.market(now))
	if s.store == nil || s.store.mode != 1 || len(s.store.lines) != 1 {
		t.Fatal("store missing")
	}
	ask := func(text, want string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		testTradeWhisper(t, w, s, p, now, text, want)
		if p.viewedStore != nil {
			t.Fatal("opened window")
		}
	}
	ask("сколько стоит хилка?", "осталось 10 шт. по 9 аден")
	exec := logisticsSQL(t, w)
	exec("INSERT INTO player_accounts(username,password_hash) VALUES ('other_customer','ordinary')")
	at := position(s.selected)
	var id int32
	must(w.g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
		VALUES ('other_customer',0,'Visitor',0,0,0,0,0,$1,$2,$3) RETURNING object_id`, at.x-80, at.y, at.z).Scan(&id))
	exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000)", id)
	b := &play{ctx: ctx, game: w.g, user: "other_customer", stream: &stream{Conn: &packetSink{}}}
	must(b.list(ctx))
	must(b.process(ctx, packet{13}.ints(0)))
	must(b.process(ctx, packet{3}))
	defer b.leave()
	b.publishPeer()
	must(b.syncPeers())
	must(s.syncPeers())
	b.target = s.actor.id
	must(b.selectPeer(b.peers[b.target]))
	if b.viewedStore != s.store {
		t.Fatal("window missing")
	}
	now = testStoreOrder(t, w, b, packet{0x79}.ints(b.target, 1, s.itemObject(1060), 4, 9), now)
	ask("беру всё", "Осталось только 6 шт. вместо 10")
	ask("сколько осталось?", "осталось 6 шт.")
	ask("да", "итого 54 адены")
	for _, a := range []*play{s, p, b} {
		must(a.loadBags(ctx))
	}
	if s.count(1060) != 76 || s.count(57) != 36 || b.count(1060) != 4 || b.count(57) != 49964 || p.count(57) != 50000 || p.count(1060) != 0 || s.store == nil || s.store.lines[0].qty != 6 {
		t.Fatal("chat affected trade")
	}
	t.Log("second customer took 4, first customer rechecked 6 without ordering")
}
