// Backed shop orders. Adapted from OfferQuery.fill, betterOffer,
// ColdMarketService.planPurchase and ReadyTradeChoice (L2Solo a09aef1).
package population

import (
	"math"
	"sort"
)

// ShopLine is an admitted, unenchanted sell line in the buyer's snapshot.
// Record and Line identify the exact stock held by the board.
type ShopLine struct {
	Owner, Record, Line   int64
	Revision              uint64
	Item                  int
	Price, Count, Claimed int64
	Player, Refused       bool
}

type TownBook struct {
	Town     string
	Trip     float64 // time in Adena plus fees, used for comparison only
	NPC      int64   // actual instance
	NPCPrice int64
	Lines    []ShopLine
}
type Book struct {
	Towns    []TownBook
	MaxPrice int64 // zero means no ceiling
	Wish     Wish
}
type TradeView struct {
	Board       *BoardView
	Books       map[int]Book
	Forecasts   map[int64]Forecast // by physical stack
	Horizon     float64
	ListingTown string
	FreeSlots   int
	Listed      map[int64]bool
}

type Fill struct {
	Line   ShopLine
	Amount int64
}
type Purchase struct {
	Town                                 string
	Item                                 int
	Units, Cost, NPC, NPCPrice, NPCUnits int64
	Lines                                []Fill
	Landed                               float64
	Whole                                bool
}

func (l ShopLine) eligible(buyer int64, item int) bool {
	return !l.Refused && l.Item == item && l.Owner > 0 && l.Owner != buyer && l.Record > 0 && l.Line > 0 && l.Revision > 0 &&
		l.Count > l.Claimed && l.Claimed >= 0 && l.Price > 0 && l.Price <= math.MaxInt32
}
func (b TownBook) fill(buyer int64, item int, amount, money, ceiling int64) Purchase {
	p := Purchase{Town: b.Town, Item: item}
	npc := b.NPCPrice
	if b.NPC <= 0 || npc <= 0 || npc > ceiling {
		npc = 0
	}
	lines := append([]ShopLine(nil), b.Lines...)
	sort.SliceStable(lines, func(i, j int) bool {
		a, c := lines[i], lines[j]
		if a.Price != c.Price {
			return a.Price < c.Price
		}
		if a.Player != c.Player {
			return a.Player
		}
		if a.Record != c.Record {
			return a.Record < c.Record
		}
		return a.Line < c.Line
	})
	seen := map[[2]int64]bool{}
	for _, l := range lines {
		if p.Units == amount {
			break
		}
		key := [2]int64{l.Record, l.Line}
		if seen[key] || !l.eligible(buyer, item) || l.Price > ceiling || npc > 0 && l.Price > npc {
			continue
		}
		seen[key] = true
		n := min(amount-p.Units, l.Count-l.Claimed, (money-p.Cost)/l.Price)
		if n <= 0 {
			break
		}
		p.Lines = append(p.Lines, Fill{l, n})
		p.Cost += l.Price * n
		p.Units += n
	}
	if npc > 0 && p.Units < amount {
		p.NPCUnits = min(amount-p.Units, (money-p.Cost)/npc)
		if p.NPCUnits > 0 {
			p.NPC, p.NPCPrice = b.NPC, npc
			p.Units += p.NPCUnits
			p.Cost += p.NPCUnits * npc
		}
	}
	p.Landed = float64(p.Cost) + b.Trip
	p.Whole = p.Units == amount
	return p
}

// Cheapest prefers complete purchases, then the lowest cost per unit
// including a single trip. Partial quotes are useful for ordinary errands.
func (b Book) Cheapest(buyer int64, item int, amount, money int64) Purchase {
	var best Purchase
	if buyer <= 0 || item <= 0 || amount <= 0 || amount > math.MaxInt32 || money <= 0 || b.MaxPrice < 0 {
		return best
	}
	cap := min(b.MaxPrice, int64(math.MaxInt32))
	if cap == 0 {
		cap = math.MaxInt32
	}
	for _, town := range b.Towns {
		if town.Town == "" || !(town.Trip >= 0) || math.IsInf(town.Trip, 0) {
			continue
		}
		p := town.fill(buyer, item, amount, min(money, math.MaxInt32), cap)
		if p.Units == 0 {
			continue
		}
		if best.Units == 0 || p.Whole && !best.Whole {
			best = p
			continue
		}
		if best.Whole != p.Whole {
			continue
		}
		cost, old := p.Landed/float64(p.Units), best.Landed/float64(best.Units)
		if cost < old || cost == old && p.Town < best.Town {
			best = p
		}
	}
	return best
}

// Settlement is an immutable transfer proposal for the authoritative
// adapter. The board holds the goods already. No balances are changed here.
type Settlement struct {
	Buyer                    int64
	Item                     int
	Units, Debit, NPCRevenue int64
	Credits                  map[int64]int64
}

// Resolve rechecks the precise lines at the point of exchange. A changed
// owner, price or revision invalidates the order, even at equal total cost.
func (p Purchase) Resolve(buyer int64, town TownBook, money int64) (Settlement, bool) {
	var invalid Settlement
	if buyer <= 0 || p.Item <= 0 || p.Town == "" || town.Town != p.Town || p.Units < 1 || p.Units > math.MaxInt32 || p.Cost < 1 || p.Cost > math.MaxInt32 || p.Cost > money || p.NPCUnits < 0 || p.NPCUnits > p.Units {
		return invalid, false
	}
	if p.NPCUnits > 0 && (town.NPC != p.NPC || p.NPC <= 0 || town.NPCPrice != p.NPCPrice || p.NPCPrice <= 0 || p.NPCPrice > math.MaxInt32) {
		return invalid, false
	}
	out := Settlement{Buyer: buyer, Item: p.Item, Units: p.NPCUnits, NPCRevenue: p.NPCUnits * p.NPCPrice, Credits: map[int64]int64{}}
	out.Debit = out.NPCRevenue
	type key struct{ record, line int64 }
	live := map[key]ShopLine{}
	for _, l := range town.Lines {
		k := key{l.Record, l.Line}
		if _, exists := live[k]; exists {
			return invalid, false
		}
		live[k] = l
	}
	for _, f := range p.Lines {
		l := f.Line
		k := key{l.Record, l.Line}
		cur := live[k]
		if !cur.eligible(buyer, p.Item) || cur.Owner != l.Owner || cur.Price != l.Price || cur.Revision != l.Revision || l.Item != p.Item ||
			f.Amount <= 0 || f.Amount > cur.Count-cur.Claimed || f.Amount > p.Units-out.Units {
			return invalid, false
		}
		delete(live, k)
		out.Units += f.Amount
		out.Credits[l.Owner] += l.Price * f.Amount
		out.Debit += l.Price * f.Amount
	}
	if out.Debit != p.Cost || out.Units != p.Units {
		return invalid, false
	}
	return out, true
}

// Rebuild after arrival from the current book. The server must resolve
// the submitted physical rows again before its atomic exchange.
func (s SupplyView) tradeOrder(h Hunter, p EconomyPlan) (Command, bool) {
	if s.Economy == nil || s.Economy.Trade == nil || s.Supplies.Rates.Closed {
		return Command{}, false
	}
	market := s.Economy.Trade
	if len(p.Changes) > 0 {
		return Command{Intent: Intent{Action: "market_review"}, Changes: p.Changes}, true
	}
	if order := p.Purchase; order != nil {
		cmd := Command{Intent: Intent{Action: "travel_market"}, Town: order.Town, Item: order.Item}
		if !s.Travel.AtTown || s.Market.Town != order.Town {
			return cmd, true
		}
		for _, town := range market.Books[order.Item].Towns {
			if town.Town != order.Town {
				continue
			}
			if _, ok := order.Resolve(h.ID, town, s.Supplies.Wallet); !ok {
				return Command{}, false
			}
			cmd.Action = "market_buy"
			cmd.Purchase = order
			return cmd, true
		}
	}
	if b := p.Bid; b != nil {
		if !s.Travel.AtTown || s.Market.Town != b.Town {
			return Command{Intent: Intent{Action: "travel_market"}, Town: b.Town, Item: b.Item}, true
		}
		return Command{Intent: Intent{Action: "market_bid"}, Town: b.Town, Item: b.Item, Bid: b}, true
	}
	if len(p.List) > 0 && s.Travel.AtTown && s.Market.Town != "" && s.Market.Town == market.ListingTown {
		return Command{Intent: Intent{Action: "market_list"}, Town: market.ListingTown, List: p.List, AskStamps: p.AskStamps}, true
	}
	return Command{}, false
}
