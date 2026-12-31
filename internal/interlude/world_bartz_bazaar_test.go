package interlude

import (
	"math"
	"testing"
	"time"
)

func TestBartzBazaarParser(t *testing.T) {
	for _, bad := range []string{"встреча", "да", "встреча куплю -1", "встреча куплю +1", "встреча куплю 0", "встреча куплю 1.5", "встреча куплю 1,5", "встреча куплю 2147483648", "встреча продам 3 по 2"} {
		if mode, n := bazaarRequest(bad); mode != 0 || n != 0 {
			t.Fatal(bad)
		}
	}
	if mode, n := bazaarRequest("ВСТРЕЧА  куплю 3"); mode != 1 || n != 3 {
		t.Fatal(mode, n)
	}
	if mode, n := bazaarRequest("встреча продам 1"); mode != 3 || n != 1 {
		t.Fatal(mode, n)
	}
}

func bazaarFixture(t *testing.T, stock int32) (*worldTrio, *bazaarMeet) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_BAZAAR", "1")
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "")
	w, s, p := tradeTalkWorld(t, stock)
	now := time.Now()
	testTradeWhisper(t, w, s, p, now, "почём хилки?", "осталось 10 шт.")
	o := s.tradeQuestions[0].offer
	quote, ok := s.bazaarQuote(o, s.store.mode, 3, now)
	if !ok {
		t.Fatal("missing quote", o)
	}
	m := &bazaarMeet{host: s, player: p.actor, store: s.store, offer: quote, until: now.Add(3 * time.Minute)}
	if !m.validLocked() || !m.route() {
		t.Fatal("invalid fixture", m.validLocked(), m.route())
	}
	return w, m
}

func TestBartzBazaarQuote(t *testing.T) {
	for _, stock := range []int32{3, 80} {
		w, m := bazaarFixture(t, stock)
		s, o := m.host, m.offer
		now := o.until.Add(-time.Millisecond)
		if _, ok := s.bazaarQuote(o, 4-o.mode, 3, now); ok {
			t.Fatal("direction")
		}
		if _, ok := s.bazaarQuote(o, o.mode, 3, o.until); ok {
			t.Fatal("expired")
		}
		for _, n := range []int32{-1, 0, 4} {
			if _, ok := s.bazaarQuote(o, o.mode, n, now); ok {
				t.Fatal(n)
			}
		}
		for _, d := range []itemDef{{stackable: true, noTrade: true}, {stackable: true, temporary: true}, {stackable: true, category: 3}} {
			orig := w.g.defs[1060]
			w.g.defs[1060] = d
			if _, ok := s.bazaarQuote(o, o.mode, 3, now); ok {
				t.Fatal("restricted")
			}
			w.g.defs[1060] = orig
		}
		line := s.store.lines[0]
		line.qty = 2
		if err := s.privateRemainder([]goodsLine{line}); err != nil {
			t.Fatal(err)
		}
		if _, ok := s.bazaarQuote(o, o.mode, 3, now); ok {
			t.Fatal("remaining")
		}
		line.qty = 3
		line.price++
		if err := s.privateRemainder([]goodsLine{line}); err != nil {
			t.Fatal(err)
		}
		if _, ok := s.bazaarQuote(o, o.mode, 3, now); ok {
			t.Fatal("repriced")
		}
		line.price = math.MaxInt32
		o.row = line
		if err := s.privateRemainder([]goodsLine{line}); err != nil {
			t.Fatal(err)
		}
		if _, ok := s.bazaarQuote(o, o.mode, 3, now); ok {
			t.Fatal("overflow")
		}
	}
}

func TestBartzBazaarAppointment(t *testing.T) {
	for _, stock := range []int32{80, 3} {
		w, m := bazaarFixture(t, stock)
		s, p := m.host, m.player
		d := &w.giranStalls.meet
		d.active = map[*play]*bazaarMeet{s: m}
		if !d.busy(&play{}, p) || !d.busy(s, &participant{id: 200}) || !d.busy(&play{}, &participant{id: 200, owner: p.owner}) {
			t.Fatal("double booking")
		}
		row := m.offer.row
		order := goodsRequest{from: p}
		if !d.accepts(s, order, []goodsLine{row}, []goodsLine{row}) {
			t.Fatal("order rejected")
		}
		row.qty++
		if d.accepts(s, order, []goodsLine{row}, []goodsLine{row}) {
			t.Fatal("wrong quantity")
		}
		if !d.accepts(s, goodsRequest{from: &participant{id: 200}}, nil, nil) {
			t.Fatal("public customer blocked")
		}
		original := p.view.Load()
		t.Cleanup(func() { p.view.Store(original) })
		v := *original
		v.point = position(s.selected)
		v.x += 3600
		p.view.Store(&v)
		if !m.route() {
			t.Fatal("3600")
		}
		far := v
		far.x++
		p.view.Store(&far)
		if m.route() {
			t.Fatal("3601")
		}
		d.pulse(w, m.until.Add(-time.Nanosecond))
		if d.active[s] != m {
			t.Fatal("early timeout")
		}
		d.pulse(w, m.until)
		if len(d.active) > 0 {
			t.Fatal("timeout")
		}
	}
}

func TestBartzBazaarDisabledAndEquipped(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_BAZAAR", "")
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "")
	w, s, p := tradeTalkWorld(t, 80)
	testTradeWhisper(t, w, s, p, time.Now(), "почём хилки?", "осталось 10 шт.")
	if s.tradeQuestions[0].offer.owner != nil || w.giranStalls.meet.reply != nil {
		t.Fatal("implicit booking")
	}
	_, m := bazaarFixture(t, 80)
	m.host.bag()[0].EquippedSlot = 7
	if _, ok := m.host.bazaarQuote(m.offer, 1, 3, time.Now()); ok {
		t.Fatal("equipped")
	}
}

func TestBartzBazaarLifecycle(t *testing.T) {
	for _, reason := range []string{"cancel", "logout", "replacement", "off", "pending cancel", "insufficient", "accepted"} {
		t.Run(reason, func(t *testing.T) {
			w, m := bazaarFixture(t, 80)
			s, p := m.host, m.player
			now := time.Now()
			s.bartzReplyAfter = time.Time{}
			d := &w.giranStalls.meet
			d.active = map[*play]*bazaarMeet{s: m}
			switch reason {
			case "logout":
				delete(w.g.chat, p)
			case "replacement":
				if err := s.privateRemainder(s.store.lines); err != nil {
					t.Fatal(err)
				}
			case "off":
				t.Setenv("L2SOLO_BARTZ_BAZAAR", "")
			case "pending cancel", "insufficient", "accepted":
				delete(d.active, s)
				d.checking = m
				d.reply = make(chan bool, 1)
				d.reply <- reason != "insufficient"
			}
			if reason == "cancel" || reason == "pending cancel" {
				if !d.replyLocked(s, p, nil, botQuestion{text: "отбой", at: now}) {
					t.Fatal("cancel")
				}
			}
			d.pulse(w, now)
			if (d.active[s] != nil) != (reason == "accepted") || d.checking != nil {
				t.Fatal(reason)
			}
		})
	}
}
