package interlude

import (
	"strings"
	"testing"
	"time"
)

func testBartzBazaarStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_STALLS", "1")
	for _, f := range []string{"CHAT", "TRADETALK", "BAZAAR"} {
		t.Setenv("L2SOLO_BARTZ_"+f, "1")
	}
	testBartzPeerStorage(t, g)
}

func testBazaarMeeting(t *testing.T, w *worldTrio, s, p *play, bid bool) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	now := time.Now()
	must(w.market(now))
	if s.store == nil || len(s.store.lines) != 1 {
		t.Fatal("missing stall")
	}
	desk := &w.giranStalls.meet
	ask := func(text, want string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		testTradeWhisper(t, w, s, p, now, text, want)
	}
	check := func(qty int32) {
		t.Helper()
		must(s.loadBags(ctx))
		must(p.loadBags(ctx))
		want := [4]int32{80 - qty, 9 * qty, qty, 50000 - 9*qty}
		if bid {
			want = [4]int32{3 + qty, 50000 - 8*qty, 12 - qty, 8 * qty}
		}
		if got := [4]int32{s.count(1060), s.count(57), p.count(1060), p.count(57)}; got != want {
			t.Fatal("balances", got, want)
		}
	}
	command, total := "встреча куплю 3", "3 шт. по 9, всего 27"
	if bid {
		command, total = "встреча продам 3", "3 шт. по 8, всего 24"
	}
	book := func() {
		t.Helper()
		ask("почём хилки?", "осталось 10 шт.")
		s.bartzReplyAfter = time.Time{}
		desk.next = time.Time{}
		must(p.say(packet{}.text(command).ints(2).text(s.actor.name)))
		must(w.market(now))
		deadline := time.Now().Add(2 * time.Second)
		for desk.reply != nil && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
			now = time.Now()
			must(w.market(now))
		}
		m := desk.active[s]
		if m == nil || m.player != p.actor || m.offer.row.qty != 3 || m.until != now.Add(3*time.Minute) || p.viewedStore != nil {
			t.Fatal("no booking", m)
		}
		found := false
		for len(p.inbox) > 0 {
			msg := <-p.inbox
			if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[1:]) != uint32(s.actor.id) {
				continue
			}
			_, rest := readText(msg[9:], 32)
			text, _ := readText(rest, 105)
			found = found || strings.Contains(text, total)
		}
		if !found {
			t.Fatal("missing terms", total)
		}
		check(0)
	}
	book()
	ask("отбой", "встречу отменил")
	if desk.active[s] != nil {
		t.Fatal("cancel failed")
	}
	check(0)
	// Five whispers span at least one refill of CT0's four-message burst.
	time.Sleep(550 * time.Millisecond)
	now = time.Now()
	book()
	order := func(qty int32) {
		t.Helper()
		must(p.syncPeers())
		p.target = s.actor.id
		must(p.selectPeer(p.peers[s.actor.id]))
		if p.viewedStore != s.store {
			t.Fatal("no CT0 window")
		}
		cmd := packet{0x79}.ints(s.actor.id, 1, s.itemObject(1060), qty, 9)
		if bid {
			cmd = packet{0x96}.ints(s.actor.id, 1, p.itemObject(1060), 1060, 0, qty, 8)
		}
		now = testStoreOrder(t, w, p, cmd, now)
	}
	order(4)
	check(0)
	if desk.active[s] == nil {
		t.Fatal("refusal changed meeting")
	}
	order(3)
	must(w.market(now))
	check(3)
	if desk.active[s] != nil || s.store == nil || s.store.lines[0].qty != 7 {
		t.Fatal("stale meeting or wrong remainder")
	}
	t.Log("Bazaar: cancelled, mismatched order refused, three units settled via CT0", total)
}
