// Ordinary backed lines from L2Solo a09aef1 BoardLook, MarketPricing,
// BuyAdPolicy and BidPurchaseAlternative. The adapter owns all escrow.
package population

import (
	"fmt"
	"math"
)

type BidRequest struct {
	Item           int
	Target         int64 // desired total inventory, zero uses the current craft reserve
	Town           string
	Evidence       Evidence
	Terms          BidTerms
	Admitted       bool // server checked source, quest, capacity and goal eligibility
	Counter, Rival int64
}
type BidOrder struct {
	Item    int
	Town    string
	Pricing PriceStamp
}
type BoardView struct {
	Knowledge     *MarketKnowledge
	Own           []OwnLine
	Review, Visit bool         // event inputs, never a wall-clock poll
	Wants         []BidRequest // funding priority order
	Routes        map[string]MarketRoute
}
type MarketRoute struct {
	Hours float64
	Fees  int64
}

func (r MarketRoute) valid() bool {
	return r.Hours >= 0 && !math.IsInf(r.Hours, 0) && r.Fees >= 0 && r.Fees <= math.MaxInt32
}

// Compare only whole affordable purchases. Equal travel time cancels before
// rounding, so a one-Adena change in the ceiling is meaningful.
func (m TradeView) limit(actor int64, item int, town string, hour float64, money int64, d BidTerms) BidTerms {
	meet := m.Board.Routes[town]
	if d.Units < 1 {
		return d
	}
	for _, book := range m.Books[item].Towns {
		r, ok := m.Board.Routes[book.Town]
		if !ok || !r.valid() || r.Fees > money {
			continue
		}
		p := book.fill(actor, item, d.Units, money-r.Fees, math.MaxInt32)
		if !p.Whole {
			continue
		}
		extra := float64(r.Fees-meet.Fees) + (r.Hours-meet.Hours)*hour
		cap := max(0, math.Floor((float64(p.Cost)+extra)/float64(d.Units)))
		if d.PurchaseCap == nil || cap < *d.PurchaseCap {
			d.PurchaseCap = &cap
		}
	}
	return d
}
func (m TradeView) newBid(h Hunter, s Supplies, t Trader, w BidRequest, money int64) (BidOrder, bool) {
	r, ok := m.Board.Routes[w.Town]
	if !ok || !r.valid() || w.Town == "" || !w.Admitted || w.Item <= 0 || w.Item == 57 || w.Target <= 0 || w.Target > math.MaxInt32 || money <= r.Fees {
		return BidOrder{}, false
	}
	units := w.Target - max(0, s.Bag[w.Item])
	e, deals := m.Board.Knowledge.evidence(h.ID, w.Item, w.Evidence)
	b := e.Prior()
	if b.K == 0 {
		return BidOrder{}, false
	}
	terms := w.Terms
	if !(terms.Worth > 0) {
		terms.Worth = math.Exp(b.Mu)
	}
	if terms.Cap == 0 {
		terms.Cap = math.MaxInt32
	}
	money = min(money, math.MaxInt32)
	spend := money - r.Fees
	terms.Cap = min(terms.Cap, spend, int64(math.Floor(min(math.MaxInt32, terms.Worth))))
	terms.Current = 0
	roll := priceRoll(fmt.Sprintf("bid:%d:%d", h.ID, w.Item))
	for pass := 0; pass < 4 && units > 0; pass++ {
		terms.Units = units
		d := m.limit(h.ID, w.Item, w.Town, s.Rates.HourAdena, money, terms)
		c := b.Bid(t, d, roll)
		if c.Price <= 0 {
			break
		}
		count := min(units, spend/c.Price)
		if count == units {
			return BidOrder{w.Item, w.Town, PriceStamp{Price: c.Price, Count: count, Counter: max(deals, w.Counter), Rival: w.Rival, Worth: d.Worth, Sigma: b.width()}}, true
		}
		units = count
	}
	return BidOrder{}, false
}

func (m TradeView) reviewLine(h Hunter, s Supplies, t Trader, l OwnLine, free int64) (LineChange, bool) {
	out := LineChange{Record: l.Record, Line: l.Line, Revision: l.Revision, Item: l.Item, Previous: l.Previous}
	if l.Unsupported || l.Forbidden || !l.Buy && l.SaleLimit != nil && *l.SaleLimit < l.Count {
		out.Withdraw = true
		return out, true
	}
	e, deals := m.Board.Knowledge.evidence(h.ID, l.Item, l.Forecast.Evidence)
	l.Counter = max(l.Counter, deals)
	b := e.Prior()
	if b.K <= 0 {
		return out, false
	}
	b = l.observe(b, m.Board.Visit)
	sigma := l.Previous.Sigma
	if sigma <= 0 {
		sigma = b.width()
	}
	moved := math.Abs(b.Mu-math.Log(float64(l.Previous.Price))) >= sigma
	if l.Rival > 0 && l.Previous.Rival > 0 {
		moved = math.Abs(math.Log(float64(l.Rival)/float64(l.Previous.Rival))) >= sigma
	}
	forced := l.Count != l.Previous.Count || l.Fills > l.Previous.Fills
	side := "ask"
	d := l.Terms
	if l.Buy {
		side = "bid"
		route, ok := m.Board.Routes[l.Town]
		if !ok || !route.valid() {
			return out, false
		}
		d.Current, d.Units = l.Price, l.Count
		money := min(int64(math.MaxInt32), free+l.Price*l.Count)
		d = m.limit(h.ID, l.Item, l.Town, s.Rates.HourAdena, money, d)
		cash := max(0, money-route.Fees) / l.Count
		if d.Cap > 0 {
			cash = min(cash, d.Cap)
		}
		d.Cap = cash
		if !l.UnknownWorth {
			d.Cap = min(d.Cap, int64(math.Floor(min(math.MaxInt32, d.Worth))))
			forced = forced || math.Floor(d.Worth) != math.Floor(l.Previous.Worth) || l.Price > d.Cap
		}
		forced = forced || m.Board.Visit || d.PurchaseCap != nil && float64(l.Price) > *d.PurchaseCap
	}
	if !forced && !moved {
		return out, false
	}
	roll := priceRoll(fmt.Sprintf("%s:%d:%d:%d:%d:%d", side, h.ID, l.Line, l.Item, l.Counter, l.Fills))
	var price int64
	if l.Buy {
		if l.UnknownWorth {
			price = d.Cap
			if d.PurchaseCap != nil {
				price = min(price, int64(math.Floor(*d.PurchaseCap)))
			}
			if price >= l.Price {
				return out, false
			}
			d.Worth = l.Previous.Worth
		} else {
			price = b.Bid(t, d, roll).Price
		}
	} else {
		f := l.Forecast
		f.Current = l.Price
		c := f.askWith(b, t, l.Count, l.Buyback, roll)
		if l.MarketOnly || l.Item >= 1458 && l.Item <= 1462 {
			if c.NPC && c.Known {
				price = int64(math.Round(math.Exp(b.Mu)))
			} else if c.Known {
				price = c.Price
			} else {
				return out, false
			}
		} else if !c.Known {
			return out, false
		} else if !c.NPC {
			price = c.Price
		}
	}
	if price == l.Price || price > math.MaxInt32 {
		return out, false
	}
	out.Withdraw = price <= 0
	if !out.Withdraw {
		out.Next = PriceStamp{Price: price, Counter: l.Counter, Fills: l.Fills, Count: l.Count, Rival: l.Rival, Sigma: b.width()}
		if l.Buy {
			out.Next.Worth = d.Worth
		}
	}
	return out, true
}

func (m TradeView) boardPlan(h Hunter, s Supplies, p *EconomyPlan) {
	if m.Board == nil {
		return
	}
	t := h.trader(s.Rates.HourAdena, p.Budget.MoneyPrice, m.Horizon)
	free := max(0, s.Wallet-p.Budget.Protected)
	active := map[int]bool{}
	reviewed := 0
	for _, l := range m.Board.Own {
		if l.Owner != h.ID || l.Item <= 0 || l.Record <= 0 || l.Line <= 0 || l.Revision == 0 || l.Price <= 0 || l.Price > math.MaxInt32 || l.Count <= 0 || l.Count > math.MaxInt32 {
			continue
		}
		if l.Buy {
			active[l.Item] = true
		}
		if !m.Board.Review && !m.Board.Visit || reviewed >= 14 || l.Previous.Price != l.Price {
			continue
		}
		reviewed++
		if change, ok := m.reviewLine(h, s, t, l, free); ok {
			p.Changes = append(p.Changes, change)
			if l.Buy && !change.Withdraw {
				free -= max(0, change.Next.Price-l.Price) * l.Count
			}
		}
	}
	if len(p.Changes) > 0 || m.FreeSlots <= 0 || p.Purchase != nil {
		return
	}
	for _, w := range m.Board.Wants {
		if active[w.Item] {
			continue
		}
		if w.Target == 0 && p.Acquisition.Strategy == "craft" {
			w.Target = p.Keep[w.Item]
		}
		if bid, ok := m.newBid(h, s, t, w, free); ok {
			p.Bid = &bid
			return
		}
	}
}

// Matches checks the original pricing checkpoint as well as the physical
// revision. The adapter must perform this check inside its write transaction.
func (c LineChange) Matches(owner int64, live OwnLine) bool {
	return owner > 0 && live.Owner == owner && live.Record == c.Record && live.Line == c.Line &&
		live.Item == c.Item && live.Revision == c.Revision && live.Previous == c.Previous &&
		live.Price == c.Previous.Price && live.Count > 0 && (c.Withdraw || live.Count == c.Next.Count && live.Fills == c.Next.Fills && c.Next.Price > 0)
}
