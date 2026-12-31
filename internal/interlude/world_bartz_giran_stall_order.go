package interlude

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"l2solo/internal/storage"
)

type stallOrder struct {
	world  *worldTrio
	quote  *privateStore
	goods  []goodsLine
	result chan error
	left   []goodsLine
}

// The customer's protocol session waits after the unbuffered handoff.
// The world loop never waits for SQL; the same single worker slot is
// shared with peer trades, including cancellation during shutdown.
func (t *worldTrio) acceptStallOrder(s *play, r goodsRequest) {
	if r.from == nil || r.from.mapBot || r.snapshot == nil || r.snapshot.game != t.g ||
		r.from.id != r.snapshot.selected.ObjectID || r.from.owner != r.snapshot.user || r.snapshot.user == s.user ||
		!s.nearTrader(r.from) || !r.snapshot.nearPrivate(s.actor, r.quote) || s.ctx.Err() != nil {
		r.result <- errRefused
		return
	}
	own, theirs, left, ok := s.privateOrder(r)
	if !ok || !t.giranStalls.meet.accepts(s, r, own, theirs) {
		r.result <- errRefused
		return
	}
	// In a buy store the customer supplies object IDs. Reject missing or
	// substituted objects before dispatch, just as debitGoods will in SQL.
	for _, line := range theirs {
		h := r.snapshot.marketItem(line.object, line.qty, 0)
		if h == nil || h.ItemID != line.item || h.EnchantLevel != line.enchant {
			r.result <- errRefused
			return
		}
	}
	bot, player := s.goodsSnapshot(), r.snapshot
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	done := make(chan peerReceipt, 1)
	limit, buying := s.base().maxLoad, s.store.mode == 3
	order := &stallOrder{result: r.result, left: left}
	if t.giranAfterEnabled() {
		order.world, order.quote, order.goods = t, s.store, own
		if buying {
			order.goods = theirs
		}
	}
	t.peerTrade.pending = &peerTransfer{seller: s, cancel: cancel, done: done, retail: order}
	audit := s.stallAuditEnabled()
	go func() {
		done <- settleStall(ctx, bot, player, own, theirs, limit, r.limit, buying, audit)
	}()
}

func settleStall(ctx context.Context, bot, player *play, own, theirs []goodsLine, limit, otherLimit int32, buying, audit bool) peerReceipt {
	txCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	rolledBack, err := bot.tryExchange(txCtx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		lines, payment, kind := own, theirs, "ask"
		seller, buyer := bot, player
		if buying {
			lines, payment, kind = theirs, own, "bid"
			seller, buyer = player, bot
		}
		var check stallAudit
		if audit {
			if err := check.expect(seller.bag(), buyer.bag(), lines, payment); err != nil {
				return err
			}
		}
		if err := exchangeGoods(ctx, q, bot, player, own, theirs, limit, otherLimit); err != nil {
			return err
		}
		if audit {
			if err := check.verify(ctx, q, seller, buyer); err != nil {
				return err
			}
		}
		for _, line := range lines {
			ref := bot.game.defs[line.item].price
			if ref <= 0 || ref > 50000 || line.price <= 0 || line.price > ref {
				return errRefused
			}
			rate := (100*line.price + ref/2) / ref
			if err := q.RecordBotPrice(ctx, storage.RecordBotPriceParams{Actor: bot.selected.ObjectID, Kind: kind, Product: line.item, UnitPrice: line.price, Quantity: line.qty, Rate: rate}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		// Reject the quote even if a stale inventory was reloaded. Do not
		// retry an uncertain payment or publish a partially debited copy.
		if bot.game.kits == nil {
			return peerReceipt{err: err}
		}
		if e := bot.loadBags(ctx); e != nil {
			return peerReceipt{err: e}
		}
		if e := bot.loadControlLevels(ctx); e != nil {
			return peerReceipt{err: e}
		}
		if rolledBack {
			err = errRefused
		}
		// A successful reload can legitimately return an empty bag. A nil
		// receipt below is reserved for an unavailable authoritative state.
		return peerReceipt{seller: append(bag{}, bot.bag()...), err: err}
	}
	return peerReceipt{seller: bot.bag(), paid: true}
}

func (o *stallOrder) finish(s *play, r peerReceipt, now time.Time) error {
	defer func() { o.result <- r.err }()
	if r.err != nil {
		o.world = nil
	}
	if r.err != nil && r.seller == nil {
		return r.err
	}
	if goodsRejected(r.err) && slices.EqualFunc(s.bag(), r.seller, func(a, b held) bool { return a.InterludeItem == b.InterludeItem }) {
		// A rejected customer order must not evict an unchanged merchant.
		return nil
	}
	s.bags[s.actor.id] = r.seller
	if r.err != nil || len(o.left) == 0 {
		s.bazaar.reopen = now.Add(time.Minute)
	}
	o.observeGiran(s, r, now)
	if r.err != nil || len(o.left) == 0 {
		return s.closePrivate()
	}
	return s.privateRemainder(o.left)
}
