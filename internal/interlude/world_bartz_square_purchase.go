package interlude

import (
	"context"
	"os"
	"time"
)

// A delivered quote authorizes one approach, never a reservation. The
// published private store is still open to regular customers while walking.
type squarePurchase struct {
	reply  *squareReply
	until  time.Time
	walked bool
}

func (w *worldTrio) squarePurchaseEnabled() bool {
	return w.squareReplyEnabled() && os.Getenv("L2SOLO_BARTZ_PURCHASE") == "1"
}

func (m *bartzPeerMarket) markPurchase(b *play, id int32, now time.Time) {
	if m.bought == nil {
		m.bought = make(map[[2]int32]time.Time)
	}
	m.bought[[2]int32{b.actor.id, id}] = now.Add(30 * time.Minute)
}

func (p *squarePurchase) safe(g *huntingParty, now time.Time) bool {
	q := p.reply
	a := q.asker
	return now.Before(p.until) && g == q.group && len(g.members) == 1 && g.members[0] == a && g.focus == nil && g.trip == nil && !g.underAttack() &&
		a.actor == q.author && a.ownsCharacter() && a.auto == nil && len(a.pending) == 0 && a.actor.match.Load() == nil && a.actor.roster() == nil &&
		!a.actor.pendingInvite.Load() && !a.actor.inRoom.Load() && a.actor.offenseUntil.Load() <= now.UnixNano() && !now.Before(a.woundedUntil) &&
		a.health > .55*a.base().hp && !a.giranShiftThreat()
}

func (b *squareBoard) cancelPurchase() error {
	p := b.purchase
	b.purchase = nil
	a := p.reply.asker
	if p.walked && a.actor == p.reply.author && a.ownsCharacter() && len(a.move.path) > 0 {
		return a.send(a.stopMoving())
	}
	return nil
}

func (s *play) waitSquarePurchase(g *huntingParty, now time.Time) (bool, error) {
	board := s.bazaar.square
	if board == nil || board.purchase == nil || board.purchase.reply.asker != s {
		return false, nil
	}
	if !board.purchase.safe(g, now) {
		return false, board.cancelPurchase()
	}
	return true, nil
}

func (w *worldTrio) purchaseLine(q *squareReply, now time.Time) goodsLine {
	a, row := q.asker, q.lot.row
	if q.need.id != row.item || row.price <= 0 || q.need.price > 50000 || q.need != a.squareNeed() ||
		now.Before(w.peerTrade.bought[[2]int32{a.actor.id, row.item}]) {
		return goodsLine{}
	}
	ceiling := w.giranCeiling(row.item, q.need.price)
	if v := w.peerTrade.history.prices[row.item]; v > 0 {
		ceiling = min(ceiling, v)
	}
	if row.price > ceiling {
		return goodsLine{}
	}
	shots := row.item != 1060
	budget := min(a.supplyBudget(shots), a.count(57)-max(stockReserve(a.base().level), a.shotReserve()))
	row.qty = min(row.qty, q.need.count, budget/row.price, 100)
	if shots {
		cost := a.shotPouch().cost
		if cost <= 0 {
			return goodsLine{}
		}
		row.qty -= row.qty % cost
	}
	if row.qty <= 0 || !a.fitsStock([2]offer{{id: row.item, count: row.qty}}) {
		return goodsLine{}
	}
	return row
}

func (w *worldTrio) advanceSquarePurchase(now time.Time) error {
	board := &w.giranStalls.square
	p := board.purchase
	if p == nil {
		return nil
	}
	q := p.reply
	a, s := q.asker, q.lot.shop
	if !w.squarePurchaseEnabled() || w.peerTrade.pending != nil || q.index >= len(w.parties) || !p.safe(w.parties[q.index], now) ||
		!w.giranQuoter(a) || s.actor != q.merchant || !w.squareSeller(a, s, now) || !q.lot.live() {
		return board.cancelPurchase()
	}
	if p.walked && (len(a.move.path) > 0 || len(a.move.remaining) > 0) {
		return nil
	}
	board.purchase = nil
	if w.squareAvailable(q.group, now) != a {
		return nil
	}
	line := w.purchaseLine(q, now)
	if line.qty <= 0 {
		return nil
	}
	if !a.nearPrivate(s.actor, q.lot.store) {
		if !p.walked {
			if move := a.approach(position(s.selected), 100, false, now); move != nil {
				p.walked = true
				board.purchase = p
				return a.send(move)
			}
		}
		return nil
	}
	w.paySquarePurchase(q, line)
	return nil
}

// Keep bot requests out of the player handoff. Both world sessions are
// suspended by peerTrade.busy until the ordinary store worker has returned.
func (w *worldTrio) paySquarePurchase(q *squareReply, line goodsLine) {
	a, s := q.asker, q.lot.shop
	buyer, seller := a.goodsSnapshot(), s.goodsSnapshot()
	own, pay, left, ok := s.privateOrder(goodsRequest{from: a.actor, snapshot: buyer, quote: q.lot.store, order: []goodsLine{line}})
	if !ok || len(own) != 1 || own[0] != line || a.ctx.Err() != nil || s.ctx.Err() != nil {
		return
	}
	order := &stallOrder{left: left, result: make(chan error, 1)}
	if w.giranAfterEnabled() {
		order.world, order.quote, order.goods = w, s.store, own
	}
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Second)
	done := make(chan peerReceipt, 1)
	w.peerTrade.pending = &peerTransfer{seller: s, buyer: a, retail: order, cancel: cancel, done: done}
	sl, bl, audit := s.base().maxLoad, a.base().maxLoad, s.stallAuditEnabled()
	go func() {
		r := settleStall(ctx, seller, buyer, own, pay, sl, bl, false, audit)
		if r.paid {
			r.buyer, r.product = buyer.bag(), line.item
		} else if r.seller != nil {
			if err := buyer.loadBags(ctx); err != nil {
				r = peerReceipt{err: err}
			} else if err := buyer.loadControlLevels(ctx); err != nil {
				r = peerReceipt{err: err}
			} else {
				r.buyer = append(bag{}, buyer.bag()...)
			}
		}
		done <- r
	}()
}
