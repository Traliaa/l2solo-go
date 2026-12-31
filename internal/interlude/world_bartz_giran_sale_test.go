package interlude

import (
	"strings"
	"testing"
	"time"
)

func checkSaleInbox(t *testing.T, p, s *play, want string) {
	t.Helper()
	got := 0
	for len(p.inbox) > 0 {
		msg := <-p.inbox
		if len(msg) < 9 || msg[0] != 0x4a {
			continue
		}
		name, rest := readText(msg[9:], 32)
		line, tail := readText(rest, 105)
		if le.Uint32(msg[1:]) != uint32(s.actor.id) || le.Uint32(msg[5:]) != 0 || name != s.actor.name || tail == nil || len(tail) != 0 || line != want {
			t.Fatal("wrong announcement", name, line)
		}
		got++
	}
	if want == "" && got != 0 || want != "" && got != 1 {
		t.Fatal("announcement count", got, want)
	}
	if got == 1 {
		t.Log("local sale packet", want)
	}
}

func saleWorld(t *testing.T) (*worldTrio, *play, *play, *privateStore, time.Time) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_GIRAN_SALE", "1")
	w, s, p := stallWorld(t, 80)
	s.joinChat()
	p.joinChat()
	now := time.Now()
	if err := w.market(now); err != nil || s.store == nil {
		t.Fatal(err)
	}
	checkSaleInbox(t, p, s, "")
	old := s.store
	row := old.lines[0]
	row.price, row.qty = 8, 6
	if err := s.privateRemainder([]goodsLine{row}); err != nil {
		t.Fatal(err)
	}
	return w, s, p, old, now
}

func TestBartzGiranSaleDiscount(t *testing.T) {
	a := goodsLine{item: 1, object: 30, qty: 10, price: 8}
	b := goodsLine{item: 2, object: 31, qty: 8, price: 5}
	old := &privateStore{mode: 1, requests: make(chan goodsRequest), lines: []goodsLine{a, b}}
	next := *old
	a.price, a.qty, b.price = 7, 6, 3
	next.lines = []goodsLine{b, a}
	if l, ok := giranDiscount(old, &next); !ok || l != a {
		t.Fatal("order", l)
	}
	for _, bad := range []goodsLine{
		{item: 1, object: 30, qty: 6, price: 8}, {item: 1, object: 30, qty: 10, price: 9}, {item: 1, object: 30, qty: 10},
		{item: 1, object: 30, price: 7}, {item: 1, object: 32, qty: 10, price: 7}, {item: 3, object: 30, qty: 10, price: 7},
		{item: 1, object: 30, qty: 10, price: 7, enchant: 1},
	} {
		next.lines = []goodsLine{bad}
		if _, ok := giranDiscount(old, &next); ok {
			t.Fatal(bad)
		}
	}
	next.lines = []goodsLine{a}
	next.mode, old.mode = 3, 3
	if _, ok := giranDiscount(old, &next); ok {
		t.Fatal("buy store")
	}
	next.mode, old.mode = 1, 1
	next.requests = make(chan goodsRequest)
	if _, ok := giranDiscount(old, &next); ok {
		t.Fatal("new opening")
	}
}

func TestBartzGiranSaleDelivery(t *testing.T) {
	w, s, p, old, now := saleWorld(t)
	want := "[Бот] Скидка на зелье здоровья, теперь по 8 аден. Осталось 6 шт."
	s.pathDraw = func(n int) int { return n - 1 }
	p.selected.PosX = s.selected.PosX + 1250
	p.selected.PosZ++
	p.publishPeer()
	w.announceGiranSale(s, old, now)
	checkSaleInbox(t, p, s, "")
	p.selected.PosZ--
	p.publishPeer()
	for len(p.inbox) < cap(p.inbox) {
		p.inbox <- packet{37}
	}
	w.announceGiranSale(s, old, now)
	checkSaleInbox(t, p, s, "")
	a := &w.giranStalls.sale
	if len(a.sellers) != 0 || !a.next.IsZero() {
		t.Fatal("charged failed delivery")
	}
	w.announceGiranSale(s, old, now)
	checkSaleInbox(t, p, s, want)
	if a.next.Sub(now) != 33999*time.Millisecond || a.sellers[s.actor.id].Sub(now) != 180*time.Second {
		t.Fatal(a)
	}
	// Isolate each limiter. Another seller has no personal deadline.
	deadline := a.sellers[s.actor.id]
	delete(a.sellers, s.actor.id)
	w.announceGiranSale(s, old, a.next.Add(-time.Nanosecond))
	checkSaleInbox(t, p, s, "")
	a.sellers[s.actor.id] = deadline
	w.announceGiranSale(s, old, deadline.Add(-time.Nanosecond))
	checkSaleInbox(t, p, s, "")
	a.expire(deadline)
	if len(a.sellers) != 0 {
		t.Fatal("expired seller retained")
	}
	s.pathDraw = func(int) int { return 0 }
	w.announceGiranSale(s, old, deadline)
	checkSaleInbox(t, p, s, want)
	if a.next.Sub(deadline) != 19*time.Second {
		t.Fatal(a.next)
	}
}

func TestBartzGiranSaleGuards(t *testing.T) {
	for _, name := range []string{"off", "world", "chat", "stalls", "qa", "owner", "bot", "dead", "gone", "blocked", "stock"} {
		t.Run(name, func(t *testing.T) {
			w, s, p, old, now := saleWorld(t)
			switch name {
			case "off":
				t.Setenv("L2SOLO_BARTZ_GIRAN_SALE", "")
			case "world":
				w.g.server.ID = 2
			case "chat":
				t.Setenv("L2SOLO_BARTZ_CHAT", "")
			case "stalls":
				t.Setenv("L2SOLO_BARTZ_STALLS", "")
			case "qa":
				w.qa = true
			case "owner":
				s.actor.owner = "different"
			case "bot":
				p.actor.mapBot = true
			case "dead":
				p.health = 0
				p.publishPeer()
			case "gone":
				delete(w.g.chat, p.actor)
			case "blocked":
				w.g.geo.tiles = nil
			case "stock":
				s.findItem(1060).Quantity = 1
			}
			w.announceGiranSale(s, old, now)
			checkSaleInbox(t, p, s, "")
			if len(s.inbox) > 0 || !w.giranStalls.sale.next.IsZero() {
				t.Fatal("hidden delivery")
			}
		})
	}
}

func TestBartzGiranSaleLength(t *testing.T) {
	w, s, _, _, _ := saleWorld(t)
	w.g.defs[1060] = itemDef{marketName: strings.Repeat("𐐀", 24)}
	msg := s.giranSaleMessage(goodsLine{item: 1060, price: 50000, qty: 2147483647})
	_, rest := readText(msg[9:], 32)
	line, tail := readText(rest, 105)
	if tail == nil || !strings.HasPrefix(line, "[Бот] ") {
		t.Fatal(line)
	}
}
