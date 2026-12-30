package interlude

import (
	"testing"
	"time"
)

func TestBartzGiranAfter(t *testing.T) {
	for _, buy := range []bool{false, true} {
		now := time.Now()
		stock, unit := int32(80), int32(9)
		if buy {
			stock, unit = 3, 8
		}
		w, s, _ := stallWorld(t, stock)
		t.Setenv("L2SOLO_BARTZ_GIRAN_AFTER", "1")
		if err := w.market(now); err != nil || s.store == nil {
			t.Fatal(err)
		}
		a := w.giranStalls.after[s.actor.id]
		if a == nil || a.wallet != 50000 || a.lines[1060].stock != int64(stock) || a.lines[1060].listed != 10 {
			t.Fatal("opening snapshot", a)
		}
		order := func(qty int32) *stallOrder {
			l := s.store.lines[0]
			row := l
			row.qty = qty
			o := &stallOrder{world: w, quote: s.store, goods: []goodsLine{row}, result: make(chan error, 1)}
			l.qty -= qty
			if l.qty > 0 {
				o.left = []goodsLine{l}
			}
			return o
		}
		rejected := order(4)
		if err := rejected.finish(s, peerReceipt{err: errRefused, seller: s.goodsSnapshot().bag()}, now); err != nil || <-rejected.result != errRefused || a.fills != 0 {
			t.Fatal("rollback", err, a)
		}
		first := order(4)
		committed := peerReceipt{paid: true, seller: s.goodsSnapshot().bag()}
		if err := first.finish(s, committed, now); err != nil {
			t.Fatal(err)
		}
		first.observeGiran(s, committed, now)
		if a.fills != 1 || a.lines[1060].filled != 4 || a.lines[1060].turnover != int64(4*unit) || a.result != giranOpen {
			t.Fatal("duplicate partial", a)
		}
		stale := order(6)
		updated := s.store.lines[0]
		updated.price++
		if err := s.privateRemainder([]goodsLine{updated}); err != nil {
			t.Fatal(err)
		}
		stale.observeGiran(s, committed, now)
		if a.fills != 1 {
			t.Fatal("price change counted", a)
		}
		now = now.Add(time.Second)
		if err := order(6).finish(s, committed, now); err != nil {
			t.Fatal(err)
		}
		if a.fills != 2 || a.result != giranFilled || a.lines[1060].filled != 10 || a.lines[1060].turnover != int64(10*unit+6) || s.store != nil {
			t.Fatal("completion at new price", a)
		}
		if buy {
			if a.spent != 86 || a.receipts != 0 || s.bazaar.reopen.Sub(now) != 90*time.Second ||
				w.peerTrade.bought[[2]int32{s.actor.id, 1060}].Sub(now) != 30*time.Minute {
				t.Fatal("purchase", a)
			}
		} else if a.receipts != 96 || a.spent != 0 || s.bazaar.reopen.Sub(now) != 30*time.Second {
			t.Fatal("sale", a)
		}
	}
}

func TestBartzGiranAfterRepeat(t *testing.T) {
	w, s, _ := stallWorld(t, 80)
	t.Setenv("L2SOLO_BARTZ_GIRAN_AFTER", "1")
	now := time.Now()
	if err := w.market(now); err != nil {
		t.Fatal(err)
	}
	a := w.giranStalls.after[s.actor.id]
	l := s.store.lines[0]
	l.qty = 4
	o := stallOrder{world: w, quote: s.store, goods: []goodsLine{l}, left: []goodsLine{{item: 1060, qty: 6}}}
	o.observeGiran(s, peerReceipt{paid: true}, now)
	now = now.Add(5 * time.Minute)
	if err := w.market(now); err != nil || a.result != giranExpired || a.receipts != 36 || s.bazaar.reopen.Sub(now) != time.Minute {
		t.Fatal("partial timeout", err, a)
	}
	s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 6105, 41, 1), peerPiece(s, 6105, 42, 1))
	s.findItem(1060).Quantity = 53
	if _, lines := w.stallList(s, now); len(lines) != 2 || lines[0].item != 1060 || lines[0].price != 9 || lines[0].qty != 3 {
		t.Fatal("priority ignored stock", lines)
	}
	s.findItem(1060).Quantity = 50
	if _, lines := w.stallList(s, now); len(lines) != 1 || lines[0].item != 6105 {
		t.Fatal("reserve", lines)
	}
	w.expireGiranBooks(now.Add(31 * time.Minute))
	if len(w.giranStalls.after) != 0 {
		t.Fatal("expired memory retained")
	}
}

func TestBartzGiranAfterScope(t *testing.T) {
	w, s, _ := stallWorld(t, 80)
	now := time.Now()
	t.Setenv("L2SOLO_BARTZ_GIRAN_AFTER", "")
	if err := w.market(now); err != nil || len(w.giranStalls.after) != 0 {
		t.Fatal("enabled by default", err)
	}
	t.Setenv("L2SOLO_BARTZ_GIRAN_AFTER", "1")
	w.g.server.ID = 2
	if w.giranAfterEnabled() {
		t.Fatal("wrong world")
	}
	w.g.server.ID = 1
	w.giranStalls.after = map[int32]*giranAfter{}
	for i := range giranAfterLimit {
		w.giranStalls.after[int32(i)+100] = &giranAfter{result: giranExpired, closed: now.Add(time.Duration(i) * time.Second)}
	}
	w.openGiranBook(s, now)
	a := w.giranStalls.after[s.actor.id]
	if a == nil || len(w.giranStalls.after) != giranAfterLimit || w.giranStalls.after[100] != nil {
		t.Fatal("history capacity")
	}
	if err := w.market(now.Add(5 * time.Minute)); err != nil || a.result != giranExpired || s.bazaar.reopen.Sub(a.closed) != 2*time.Minute {
		t.Fatal("idle shop backoff", err, a)
	}
}
