package interlude

import (
	"maps"
	"math"
	"os"
	"time"
)

type giranBroker struct {
	turn  int
	next  time.Time
	quiet map[int32]time.Time
}

func (t *worldTrio) resaleEnabled() bool {
	return t.priceHistoryEnabled() && bartzStallsEnabled(t.g) &&
		os.Getenv("L2SOLO_BARTZ_GIRAN_TRAVEL") == "1" && os.Getenv("L2SOLO_BARTZ_RESALE") == "1"
}

// GiranBroker.spread. This is a speculative retail listing, not a
// guaranteed order. Require 8% and 25 adena after the full journey.
func resaleMargin(paid, target, fare int32) int32 {
	gain := int64(target) - int64(paid) - int64(fare)
	if paid <= 0 || target <= 0 || fare < 0 || gain < 25 || gain*100 < int64(paid)*8 {
		return 0
	}
	return int32(gain)
}

func (t *worldTrio) resalePool(now time.Time) []*huntingParty {
	b := &t.peerTrade.broker
	m := &t.giranStalls.travel
	var pool []*huntingParty
	for range min(len(t.parties), 80) {
		p := t.parties[b.turn%len(t.parties)]
		b.turn = (b.turn + 1) % len(t.parties)
		if len(p.members) != 1 || t.giranTravelBusy(p) {
			continue
		}
		s := p.members[0]
		if t.peerFree(s, now) && giranSolo(p, s, now) && !giranCenter(position(s.selected)) &&
			!now.Before(m.retry[s.actor.id]) && !now.Before(s.bazaar.reopen) {
			pool = append(pool, p)
			if len(pool) >= 24 {
				break
			}
		}
	}
	return pool
}

func (t *worldTrio) resaleOffer(now time.Time) (peerOffer, *giranJourney) {
	pool := t.resalePool(now)
	var best peerOffer
	var trip *giranJourney
	paths := map[*play][]giranLeg{}
	checks := 0
	for _, owner := range pool {
		s := owner.members[0]
		for _, v := range t.peerLots(s, now) {
			id := v.ItemID
			price := t.peerTrade.history.prices[id]
			if price <= 0 || v.def.stackable || now.Before(t.peerTrade.broker.quiet[id]) {
				continue
			}
			paid := t.peerPrice(v)
			price = min(price, t.giranCeiling(id, v.def.price), paid*120/100)
			if resaleMargin(paid, price, 0) == 0 || s.count(57) > math.MaxInt32-paid ||
				!s.fitsStock([2]offer{{id: 57, count: paid}}) {
				continue
			}
			for _, p := range pool {
				checks++
				if checks > 240 {
					return best, trip
				}
				b := p.members[0]
				if !peerNear(s, b) || b.base().level < 6 || b.count(id) != 0 || now.Before(t.peerTrade.bought[[2]int32{b.actor.id, id}]) ||
					paid > (b.count(57)-5000)/4 || !b.fitsStock([2]offer{{id: id, count: 1}}) {
					continue
				}
				legs, seen := paths[b]
				if !seen {
					if len(paths) >= 4 {
						continue
					}
					legs = t.giranRouteBy(b, true)
					paths[b] = legs
				}
				if len(legs) == 0 {
					continue
				}
				var fare int32
				for _, l := range legs {
					fare += l.fare(b.base().level)
				}
				gain := resaleMargin(paid, price, fare)
				if int64(gain) <= best.gain || paid > b.giranFunds()-fare {
					continue
				}
				spot, ok := t.giranSpot(b, legs[len(legs)-1].landing())
				if !ok {
					continue
				}
				best = peerOffer{seller: s, buyer: b, item: id, object: v.ObjectID, qty: 1, price: paid, gain: int64(gain)}
				trip = &giranJourney{party: p, legs: legs, spot: spot, mode: 1, cargo: goodsLine{item: id, price: price, qty: 1}}
			}
		}
	}
	return best, trip
}

func (t *worldTrio) giranResalePulse(now time.Time) {
	m := &t.peerTrade
	b := &m.broker
	stalls := &t.giranStalls
	if !t.resaleEnabled() || m.pending != nil || now.Before(m.next) || now.Before(b.next) ||
		len(m.history.prices) == 0 || len(stalls.travel.trips) >= 8 || len(stalls.travel.trips)+len(stalls.active) >= 120 {
		return
	}
	b.next = now.Add(5 * time.Second)
	maps.DeleteFunc(b.quiet, func(_ int32, until time.Time) bool { return !now.Before(until) })
	maps.DeleteFunc(m.bought, func(_ [2]int32, until time.Time) bool { return !now.Before(until) })
	o, j := t.resaleOffer(now)
	if j == nil {
		return
	}
	t.dispatchPeer(o, j)
	if m.pending != nil {
		if b.quiet == nil {
			b.quiet = map[int32]time.Time{}
		}
		b.quiet[o.item] = now.Add(15 * time.Minute)
	}
}

// Only a confirmed transfer can create a resale journey. CT0 creditGoods
// assigns the buyer a new object ID. No item of this template was held
// before dispatch, so bind the single new object and never substitute it.
func (t *worldTrio) startResale(s *play, j *giranJourney, now time.Time) {
	m := &t.giranStalls.travel
	v := s.findItem(j.cargo.item)
	if !t.resaleEnabled() || v == nil || s.count(j.cargo.item) != 1 || !j.canPay(s) || !giranSolo(j.party, s, now) {
		return
	}
	j.cargo.object = v.ObjectID
	if _, lines := t.giranCargo(s, j, now); len(lines) != 1 || !t.bookMarketTrip(s, j, lines, now) {
		return
	}
	if m.trips == nil {
		m.trips = map[*play]*giranJourney{}
	}
	j.last, j.until, j.stuck = position(s.selected), now.Add(5*time.Minute), now.Add(30*time.Second)
	s.huntWalk = huntWalk{}
	m.trips[s] = j
}

func (t *worldTrio) giranCargo(s *play, j *giranJourney, now time.Time) (byte, []goodsLine) {
	l := j.cargo
	if l.item == 0 {
		return t.stallList(s, now)
	}
	v := s.marketItem(l.object, 1, 0)
	if v == nil || v.ItemID != l.item || v.CharacterID != s.actor.id || v.EnchantLevel != 0 || v.Quantity != 1 ||
		v.def.stackable || l.price > t.giranCeiling(l.item, v.def.price) || l.price < giranFloor(v.def.price) ||
		s.count(57) > math.MaxInt32-l.price {
		return 0, nil
	}
	return 1, []goodsLine{l}
}
