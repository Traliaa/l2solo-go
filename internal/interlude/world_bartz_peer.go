package interlude

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"maps"
	"os"
	"time"

	"l2solo/internal/storage"
)

// Only the world loop accesses this state. A worker owns independent bag
// snapshots from dispatch until it sends the result.
type bartzPeerMarket struct {
	depot        recipeDepot
	specialty    giranSupplyMarket
	history      giranHistory
	broker       giranBroker
	pending      *peerTransfer
	next         time.Time
	turn         int
	bought       map[[2]int32]time.Time
	outsideFirst bool
}

type peerTransfer struct {
	recipe        int32
	resale        *giranJourney
	buyer, seller *play
	retail        *stallOrder
	cancel        context.CancelFunc
	done          chan peerReceipt
}

type peerReceipt struct {
	buyer, seller bag
	product       int32
	paid          bool
	err           error
}

func (m *bartzPeerMarket) busy(p *huntingParty) bool {
	if m.pending == nil {
		return false
	}
	for _, s := range p.members {
		if s == m.pending.buyer || s == m.pending.seller {
			return true
		}
	}
	return false
}

// On shutdown the next admission reads committed bags from PostgreSQL.
// Never replay a transfer with an uncertain commit result.
func (t *worldTrio) stopPeerTrade() {
	t.peerTrade.history.stop()
	if job := t.peerTrade.pending; job != nil {
		job.cancel()
		r := <-job.done
		if job.retail != nil {
			job.retail.result <- r.err
		}
		t.peerTrade.pending = nil
	}
}

func (t *worldTrio) pollPeer(now time.Time) error {
	m := &t.peerTrade
	job := m.pending
	select {
	case r := <-job.done:
		job.cancel()
		m.pending = nil
		m.next = now.Add(5 * time.Second)
		if job.retail != nil {
			if job.buyer != nil {
				if r.buyer != nil {
					job.buyer.bags[job.buyer.actor.id] = r.buyer
					job.buyer.publishPeer()
				}
				if r.paid {
					m.markPurchase(job.buyer, r.product, now)
				}
			}
			return job.retail.finish(job.seller, r, now)
		}
		if r.err != nil {
			return r.err
		}
		b, s := job.buyer, job.seller
		armor := t.receivedArmor(job, r, now)
		b.bags[b.actor.id], s.bags[s.actor.id] = r.buyer, r.seller
		var wearErr error
		if armor != 0 && t.g.db != nil {
			wearErr = t.wearDealArmor(b, armor, now, func(p packet) error { return b.process(b.ctx, p) })
		}
		if r.paid {
			m.markPurchase(b, r.product, now)
			if job.resale != nil {
				t.startResale(b, job.resale, now)
			}
		}
		b.publishPeer()
		s.publishPeer()
		if wearErr != nil {
			return wearErr
		}
		if r.paid && job.recipe != 0 {
			return t.finishGiranProduction(b, job.recipe, r.product, now)
		}
	default:
	}
	return nil
}

func (t *worldTrio) bartzPeerPulse(now time.Time) error {
	m := &t.peerTrade
	if m.pending != nil {
		return t.pollPeer(now)
	}
	if t.qa || now.Before(m.next) || !bartzPeerEnabled(t.g) && !bartzGiranEnabled(t.g) {
		return nil
	}
	m.next = now.Add(5 * time.Second)
	maps.DeleteFunc(m.bought, func(_ [2]int32, until time.Time) bool { return !now.Before(until) })
	offer := t.tradeOffer(now)
	if offer.buyer == nil || !t.peerValid(offer, now) {
		return nil
	}
	t.dispatchPeer(offer, nil)
	return nil
}

func (t *worldTrio) dispatchPeer(offer peerOffer, resale *giranJourney) {
	m := &t.peerTrade
	b, s := offer.buyer, offer.seller
	wallet := b.findItem(57)
	total := offer.price * offer.qty
	if wallet == nil || wallet.CharacterID != b.actor.id || b.marketItem(wallet.ObjectID, total, 0) == nil {
		return
	}
	money := goodsLine{object: wallet.ObjectID, item: 57, qty: total}
	gear := goodsLine{object: offer.object, item: offer.item, qty: offer.qty, price: offer.price}
	rate := int32(80)
	if offer.giran {
		ref := t.g.defs[offer.item].price
		rate = (100*offer.price + ref/2) / ref
	}
	buyer, seller := b.goodsSnapshot(), s.goodsSnapshot()
	bLimit, sLimit := b.base().maxLoad, s.base().maxLoad
	ctx, cancel := context.WithTimeout(b.ctx, 2*time.Second)
	done := make(chan peerReceipt, 1)
	m.pending = &peerTransfer{buyer: b, seller: s, cancel: cancel, done: done, resale: resale, recipe: offer.recipe}
	go func() {
		done <- settlePeer(ctx, buyer, seller, money, gear, bLimit, sLimit, rate)
	}()
}

func bartzPeerEnabled(g *Game) bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_PEER") == "1"
}

func (t *worldTrio) peerValid(o peerOffer, now time.Time) bool {
	if t.giranStalls.travel.trips[o.buyer] != nil || t.giranStalls.travel.trips[o.seller] != nil {
		return false
	}
	if !t.peerFree(o.buyer, now) || !t.peerFree(o.seller, now) || !peerNear(o.seller, o.buyer) {
		return false
	}
	if o.giran {
		return t.giranValid(o, now)
	}
	if o.qty != 1 {
		return false
	}
	for _, v := range t.peerLots(o.seller, now) {
		if v.ObjectID == o.object && v.ItemID == o.item && t.peerPrice(v) == o.price && peerBid(o.buyer, v, o.price) > 0 {
			return true
		}
	}
	return false
}

// Only private snapshots cross the goroutine boundary. exchangeGoods locks
// both owners and compares the entire inventory before taking either item.
// The price observation commits in exactly the same transaction.
func settlePeer(ctx context.Context, b, s *play, money, gear goodsLine, bLimit, sLimit, rate int32) peerReceipt {
	txCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	err := b.commitExchange(txCtx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		if err := exchangeGoods(ctx, q, b, s, []goodsLine{money}, []goodsLine{gear}, bLimit, sLimit); err != nil {
			return err
		}
		return q.RecordBotPrice(ctx, storage.RecordBotPriceParams{Actor: s.selected.ObjectID, Kind: "ask", Product: gear.item, UnitPrice: gear.price, Quantity: gear.qty, Rate: rate})
	})
	if err != nil {
		// Stale bag, rollback or uncertain commit. Never retry a payment.
		// Read both inventories afresh before releasing either party.
		if !goodsRejected(err) {
			slog.Warn("bot equipment trade interrupted", "error", err)
		}
		if b.game.kits == nil {
			return peerReceipt{err: err}
		}
		for _, p := range []*play{b, s} {
			if e := p.loadBags(ctx); e != nil {
				return peerReceipt{err: errors.Join(err, e)}
			}
			if e := p.loadControlLevels(ctx); e != nil {
				return peerReceipt{err: errors.Join(err, e)}
			}
		}
	}
	return peerReceipt{buyer: b.bag(), seller: s.bag(), product: gear.item, paid: err == nil}
}
