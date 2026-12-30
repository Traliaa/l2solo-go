package interlude

import (
	"math"
	"os"
	"slices"
	"time"
)

func (t *worldTrio) giranDemandEnabled() bool {
	return t.priceHistoryEnabled() && bartzStallsEnabled(t.g) && os.Getenv("L2SOLO_BARTZ_DEMAND") == "1"
}

// CT0 records the bot's side. A filled ask consumed stock, a filled bid
// brought stock in. No published order counts as a completed transaction.
type giranFlow struct {
	units, adena   int64
	owners, volume float64
}

type giranDemand struct {
	asks, bids giranFlow
}

func (d *giranDemand) record(f giranFill, decay float64) {
	side := &d.asks
	if f.kind == "bid" {
		side = &d.bids
	}
	// 4096 observations of at most 100000 units worth 50000 each.
	side.units += int64(f.units)
	side.adena += int64(f.units) * int64(f.price)
	side.owners += decay
	side.volume += decay * float64(min(f.units, 30))
}

// PriceBook.Orders pressure in basis points. Limit each account's
// influence and the total departure from the CT0 reference quote.
func (d giranDemand) pressure(available giranFlow) int32 {
	buy := d.asks.owners + math.Sqrt(d.asks.volume)
	sell := d.bids.owners + available.owners + math.Sqrt(d.bids.volume+available.volume)
	return int32(math.Round(2450 * (buy - sell) / (buy + sell + 9)))
}

// Survey the other currently published sell menus once for all products.
// The world loop owns these stores. Ignore pending, expired and stale lots.
func (t *worldTrio) giranPressure(s *play, now time.Time) map[int32]int32 {
	book := t.peerTrade.history.demand
	if len(book) == 0 || !t.giranDemandEnabled() || !t.giranQuoter(s) {
		return nil
	}
	available := map[int32]giranFlow{}
	for r := range t.giranStalls.active {
		if r == s || !t.currentGiranStore(r, 1, now) || s.user == r.user || r.actor.id == s.actor.id {
			continue
		}
		if pending := t.peerTrade.pending; pending != nil && pending.seller == r {
			continue
		}
		for _, l := range r.store.lines {
			if _, ok := book[l.item]; !ok || l.qty <= 0 || l.enchant != 0 {
				continue
			}
			v := r.marketItem(l.object, l.qty, 0)
			if v == nil || v.ItemID != l.item || v.EnchantLevel != 0 || v.CharacterID != r.actor.id {
				continue
			}
			a := available[l.item]
			a.owners++
			a.volume += float64(min(30, l.qty))
			available[l.item] = a
		}
	}
	pressure := make(map[int32]int32, len(book))
	for id, d := range book {
		pressure[id] = d.pressure(available[id])
	}
	return pressure
}

func (t *worldTrio) rankGiranLots(lots []giranLot, pressure map[int32]int32) {
	if len(lots) < 2 {
		return
	}
	special := t.specialtyEnabled() && t.giranQuoter(lots[0].seller)
	if len(pressure) == 0 && !special {
		return
	}
	var preferred giranKind
	if special {
		preferred = giranSpecialty(lots[0].seller.user)
	}
	score := func(l giranLot) int32 {
		p := pressure[l.v.ItemID]
		if special && preferred == l.product.kind {
			p += 400
		}
		return p
	}
	slices.SortStableFunc(lots, func(a, b giranLot) int {
		x, y := a.v.ItemID, b.v.ItemID
		if left, right := score(a), score(b); left != right {
			return int(right - left)
		}
		// Prefer the higher settled turnover on equally sought goods.
		if pressure[x] != pressure[y] {
			return int(pressure[y] - pressure[x])
		}
		if pressure[x] > 0 {
			book := t.peerTrade.history.demand
			if book[x].asks.adena > book[y].asks.adena {
				return -1
			}
			if book[x].asks.adena < book[y].asks.adena {
				return 1
			}
		}
		return 0
	})
}

func (t *worldTrio) giranAsk(id, ref int32, gear bool, pressure int32) int32 {
	base := (ref*90 + 50) / 100
	if p := t.peerTrade.history.prices[id]; gear && p > 0 {
		base = p
	}
	ceiling := t.giranCeiling(id, ref)
	if pressure == 0 {
		return min(base, ceiling)
	}
	delta := min(500, max(-500, pressure))
	return min(ceiling, max(giranFloor(ref), (base*10000+ref*delta+5000)/10000))
}

// Keep the remainder and its object IDs. Re-anchor a competition discount
// only if the underlying market price changed. Never accumulate markups.
func (t *worldTrio) demandLines(s *play, q *giranStallQuote, now time.Time) []goodsLine {
	lines := s.store.lines
	pressure := t.giranPressure(s, now)
	if len(pressure) == 0 {
		return lines
	}
	out := slices.Clone(lines)
	base := slices.Clone(q.base)
	room := int64(math.MaxInt32 - s.count(57))
	for i, l := range lines {
		if p, ok := pressure[l.item]; ok {
			v := s.marketItem(l.object, l.qty, 0)
			if v == nil || v.ItemID != l.item || v.EnchantLevel != l.enchant {
				return lines
			}
			price := t.giranAsk(l.item, v.def.price, !v.def.stackable, p)
			if price < giranFloor(v.def.price) {
				return lines
			}
			for j, b := range base {
				if b.object == l.object && b.item == l.item && b.price != price {
					out[i].price, base[j].price = price, price
					break
				}
			}
		}
		room -= int64(out[i].price) * int64(l.qty)
		if room < 0 {
			return lines
		}
	}
	q.base = base
	return out
}
