package interlude

import (
	"testing"
	"time"
)

func TestBartzSquarePurchase(t *testing.T) {
	for _, reason := range []string{"off", "muted", "price", "changed", "seller gone", "danger", "expired", "demand", "history", "wallet", "same account", "player", "QA", "worker", "arrived"} {
		t.Run(reason, func(t *testing.T) {
			w, a, b, p, now := replyWorld(t, true)
			board := &w.giranStalls.square
			q := board.reply
			t.Setenv("L2SOLO_BARTZ_PURCHASE", "1")
			switch reason {
			case "off":
				t.Setenv("L2SOLO_BARTZ_PURCHASE", "")
			case "muted":
				board.listeners[p.actor].muted = true
			}
			now = now.Add(squareReplyDelay)
			if err := w.market(now); err != nil {
				t.Fatal(err)
			}
			if reason == "off" || reason == "muted" {
				if board.purchase != nil || len(a.move.path) != 0 {
					t.Fatal("unexpected approach")
				}
				return
			}
			if board.purchase == nil || len(a.move.path) == 0 || w.purchaseLine(q, now).qty != 10 {
				t.Fatal("missing walk", board.purchase, len(a.move.path), w.purchaseLine(q, now))
			}
			switch reason {
			case "price", "changed":
				row := b.store.lines[0]
				if reason == "price" {
					row.price--
				}
				if err := b.privateRemainder([]goodsLine{row}); err != nil {
					t.Fatal(err)
				}
			case "seller gone":
				delete(w.g.chat, b.actor)
			case "danger":
				a.woundedUntil = now.Add(time.Minute)
				if busy, err := a.waitSquarePurchase(w.parties[0], now); busy || err != nil {
					t.Fatal("held in danger", err)
				}
			case "expired":
				now = board.purchase.until
			case "same account":
				b.user = a.user
			case "player":
				a.actor.mapBot = false
			case "QA":
				w.qa = true
			case "worker":
				w.peerTrade.pending = &peerTransfer{}
			case "demand", "wallet", "history", "arrived":
				now = now.Add(8 * time.Second)
				a.advance(now)
				a.publishPeer()
				if !a.nearPrivate(b.actor, b.store) {
					t.Fatal("no arrival", position(a.selected))
				}
				switch reason {
				case "demand":
					a.findItem(1060).Quantity++
				case "wallet":
					a.findItem(57).Quantity = stockReserve(a.base().level)
				case "history":
					w.peerTrade.history.prices = map[int32]int32{1060: 8}
				case "arrived":
					own, pay, left, ok := b.privateOrder(goodsRequest{quote: q.lot.store, snapshot: a.goodsSnapshot(), order: []goodsLine{w.purchaseLine(q, now)}})
					if !ok || len(own) != 1 || own[0].qty != 10 || pay[0].qty != 90 || len(left) != 0 {
						t.Fatal("price order", own, pay, left)
					}
					w.peerTrade.markPurchase(a, 1060, now)
				}
			}
			if err := w.advanceSquarePurchase(now); err != nil {
				t.Fatal(err)
			}
			if board.purchase != nil || len(a.move.path) > 0 || a.count(57) > 50000 || b.count(1060) != 80 {
				t.Fatal("plan not cleared")
			}
		})
	}
}
