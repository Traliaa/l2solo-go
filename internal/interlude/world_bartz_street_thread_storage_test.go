package interlude

import (
	"testing"
)

func testBartzThreadStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_STREET", "1")
	t.Setenv("L2SOLO_BARTZ_THREAD", "1")
	testBartzStreetStorage(t, g)
}

func threadListener(t *testing.T, w *worldTrio, s, h *play) *play {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	const user = "thread_observer"
	exec := logisticsSQL(t, w)
	exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
	at := position(h.selected)
	var id int32
	must(w.g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,'Witness',0,0,0,0,0,$2,$3,$4) RETURNING object_id`, user, at.x+100, at.y, at.z).Scan(&id))
	exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	p := &play{ctx: ctx, game: w.g, user: user, stream: &stream{Conn: &packetSink{}}}
	must(p.list(ctx))
	must(p.process(ctx, packet{13}.ints(0)))
	must(p.process(ctx, packet{3}))
	p.publishPeer()
	syncPlayers(t, p, h, s)
	return p
}

func checkThreadStep(t *testing.T, i int, s, h, other *play, v *streetWalk) {
	t.Helper()
	// Ordinary broadcasts are public. Only the original asker owns the
	// context, even when another human also received the same response.
	ask := func(a, b *play, text string, ch int32) {
		t.Helper()
		if err := a.say(packet{}.text(text).ints(ch)); err != nil {
			t.Fatal(err)
		}
		select {
		case msg := <-b.inbox:
			if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[1:]) != uint32(a.actor.id) || le.Uint32(msg[5:]) != uint32(ch) {
				t.Fatal("unexpected chat", msg)
			}
		default:
			t.Fatal("missing public question", text)
		}
	}
	switch i {
	case 0:
		// The second listener heard the initial question too.
		checkSaleInbox(t, other, h, "Walker, где лавки?")
	case 6:
		checkSaleInbox(t, other, s, "[Бот] Visitor, рынок на площади Гирана. Сейчас торгует Seller.")
		ask(other, h, "цена?", 0)
	case 7:
		if v.input != nil || v.thread == nil || v.thread.human != h.actor {
			t.Fatal("another listener inherited thread")
		}
		ask(h, other, "цена?", 8)
	case 8:
		if v.input != nil {
			t.Fatal("cross-channel follow-up")
		}
		ask(h, other, "почём?", 0)
	case 18:
		for _, p := range []*play{h, other} {
			checkSaleInbox(t, p, s, "[Бот] Visitor, у Seller зелье здоровья по 9 аден.")
		}
		ask(h, other, "сколько осталось?", 0)
	case 30:
		for _, p := range []*play{h, other} {
			checkSaleInbox(t, p, s, "[Бот] Visitor, у Seller осталось 10 шт. (зелье здоровья).")
		}
		if v.thread == nil || v.thread.said != streetPrice|streetStock {
			t.Fatal("wrong context")
		}
		t.Log("Street.follows: one speaker, original channel and listener, current CT0 price and stock")
	}
}
