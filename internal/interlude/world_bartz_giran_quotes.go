package interlude

import (
	"math"
	"time"
)

// PriceBook.Orders.Side: one vote per owner, cap each order's effect
// on volume. Multiple nearby sellers cannot multiply the same demand.
type giranSide map[int32]int32

func (s giranSide) weight() float64 {
	var units int32
	for _, qty := range s {
		units += min(qty, 30)
	}
	return float64(len(s)) + math.Sqrt(float64(units))
}

type giranOrders struct {
	asks, bids giranSide
}

func giranFloor(ref int32) int32 {
	return max(ref/2+1, (ref*74+99)/100)
}

func (t *worldTrio) giranCeiling(id, ref int32) int32 {
	for _, v := range t.campus.vendors {
		if v.id == id && v.price > 0 {
			ref = min(ref, v.price)
		}
	}
	return ref
}

// GiranQuotes.benchmark/undercut. Start at 90% of CT0 reference for
// balanced orders, then apply PriceBook's bounded pressure. A competing
// seller can concede 1–2%, never crossing the protected floor.
func (o *giranOrders) quote(l giranLot, ceiling int32) int32 {
	ref := l.v.def.price
	floor := giranFloor(ref)
	if len(o.bids) == 0 || len(o.asks) == 0 || ceiling < floor {
		return 0
	}
	s, d := o.asks.weight(), o.bids.weight()
	pressure := int32(math.Round(2450 * (d - s) / (d + s + 9)))
	price := (ref*(9000+pressure) + 5000) / 10000
	price = min(ceiling, max(floor, price))
	if len(o.asks) > 1 {
		step := 1 + ((l.seller.actor.id ^ l.product.id) & 1)
		price = max(floor, price-max(1, price*step/100))
	}
	return price
}

type giranPair struct {
	lot   giranLot
	buyer *play
}

// A survey belongs to one market pulse. Discard every order afterwards,
// including quotes invalidated by a concurrent inventory change.
func (t *worldTrio) giranMatch(pool []*play, now time.Time) peerOffer {
	if len(pool) < 2 {
		return peerOffer{}
	}
	books := map[giranProduct]*giranOrders{}
	ceilings := map[int32]int32{}
	var pairs []giranPair
	checked, comparisons := 0, 0
survey:
	for _, s := range pool {
		for _, l := range t.giranLots(s, now) {
			checked++
			if checked > 260 {
				break survey
			}
			for _, b := range pool {
				if s == b {
					continue
				}
				comparisons++
				if comparisons > 480 {
					break survey
				}
				if !peerNear(s, b) {
					continue
				}
				qty, _ := t.giranBid(b, l, giranFloor(l.v.def.price), now)
				if qty == 0 {
					continue
				}
				book := books[l.product]
				if book == nil {
					book = &giranOrders{asks: giranSide{}, bids: giranSide{}}
					books[l.product] = book
					ceilings[l.product.id] = l.v.def.price
				}
				book.asks[s.actor.id] = l.qty
				book.bids[b.actor.id] = max(book.bids[b.actor.id], qty)
				pairs = append(pairs, giranPair{l, b})
			}
		}
	}
	if len(pairs) == 0 {
		return peerOffer{}
	}
	// Read the indexed merchant list once for the whole square.
	for _, v := range t.campus.vendors {
		if v.price > 0 && v.price < ceilings[v.id] {
			ceilings[v.id] = v.price
		}
	}
	var best peerOffer
	for _, p := range pairs {
		l, b := p.lot, p.buyer
		s, id := l.seller, l.product.id
		price := books[l.product].quote(l, ceilings[id])
		qty, gain := t.giranBid(b, l, price, now)
		if qty <= 0 || gain < best.gain || s.count(57) > math.MaxInt32-price*qty {
			continue
		}
		dist := distance3(position(s.selected), position(b.selected))
		if gain == best.gain && (price > best.price || price == best.price && dist >= best.distance) {
			continue
		}
		if !s.fitsStock([2]offer{{id: 57, count: price * qty}}) {
			continue
		}
		best = peerOffer{buyer: b, seller: s, object: l.v.ObjectID, item: id, price: price, gain: gain, distance: dist, qty: qty, giran: true}
	}
	return best
}
