// L2Solo a09aef1 MarketCounters, PriceLearning, KnowledgeLearning and
// PriceBelief. Feed confirmed board settlements in journal sequence order.
package population

import (
	"fmt"
	"math"
	"slices"
)

type Deal struct {
	Sequence                     uint64
	Item                         int
	Category                     string // resolved counterOf, e.g. "material none"
	Price, Amount, Seller, Buyer int64
	First                        float64
}
type itemHistory struct {
	prices []int64
	deals  int64
}
type categoryHistory struct {
	deals   int64
	index   float64
	indexed bool
	own     map[int64]int64
}

// MarketHistory is owned by one serial consumer. Read snapshots between
// settlements. One deal carries one observation regardless of stack size.
type MarketHistory struct {
	last     uint64
	items    map[int]itemHistory
	counters map[string]categoryHistory
}

func (m *MarketHistory) Record(d Deal, learning bool) bool {
	if d.Sequence <= m.last || d.Item <= 0 || d.Item == 57 || d.Category == "" || d.Price <= 0 || d.Price > math.MaxInt32 || d.Amount <= 0 || d.Buyer == d.Seller && d.Buyer > 0 {
		return false
	}
	if m.items == nil {
		m.items = map[int]itemHistory{}
		m.counters = map[string]categoryHistory{}
	}
	m.last = d.Sequence
	i := m.items[d.Item]
	if len(i.prices) == 21 {
		copy(i.prices, i.prices[1:])
		i.prices = i.prices[:20]
	}
	i.prices = append(i.prices, d.Price)
	i.deals++
	m.items[d.Item] = i
	c := m.counters[d.Category]
	c.deals++
	if d.First > 0 && !math.IsInf(d.First, 0) {
		v := math.Log(float64(d.Price) / d.First)
		if c.indexed {
			c.index += (v - c.index) / 32
		} else {
			c.index = v
			c.indexed = true
		}
	}
	if learning {
		if c.own == nil {
			c.own = map[int64]int64{}
		}
		for _, id := range []int64{d.Seller, d.Buyer} {
			if id > 0 {
				c.own[id]++
			}
		}
	}
	m.counters[d.Category] = c
	return true
}

type MarketKnowledge struct {
	History       *MarketHistory
	Categories    map[int]string
	Understanding *float64 // nil uses the original 0.3
	Enabled       bool
}

func (k *MarketKnowledge) evidence(actor int64, id int, e Evidence) (Evidence, int64) {
	if k == nil || k.History == nil {
		return e, 0
	}
	if item := k.History.items[id]; len(item.prices) > 0 {
		prices := slices.Clone(item.prices)
		slices.Sort(prices)
		e.Median = float64(prices[len(prices)/2])
		e.Deals = float64(item.deals)
	}
	category := k.Categories[id]
	c := k.History.counters[category]
	if c.indexed {
		idx := c.index
		e.Index = &idx
	}
	e.Bias = 0
	if k.Enabled && category != "" {
		u := .3
		if k.Understanding != nil && !math.IsNaN(*k.Understanding) && !math.IsInf(*k.Understanding, 0) {
			u = min(1, max(0, *k.Understanding))
		}
		magnitude := .03 + .17*(1-u)*math.Pow(.5, float64(c.own[actor])/3)
		e.Bias = (2*priceRoll(fmt.Sprintf("n45e:%d:%d", actor, id)) - 1) * magnitude
	}
	return e, c.deals
}

type PriceStamp struct {
	Price, Counter, Fills, Count, Rival int64
	Sigma, Worth                        float64
}
type OwnLine struct {
	ShopLine
	Buy                                              bool
	Previous                                         PriceStamp
	Fills, Rival, Counter, Buyback                   int64
	Forecast                                         Forecast
	Terms                                            BidTerms
	Town                                             string
	SaleLimit                                        *int64 // legal surplus after reservations
	Unsupported, Forbidden, MarketOnly, UnknownWorth bool
}
type LineChange struct {
	Record, Line   int64
	Revision       uint64
	Item           int
	Previous, Next PriceStamp
	Withdraw       bool
}

// Line observations are relative to the last accepted price. Never feed the
// posterior back into the next review as a new prior.
func (l OwnLine) observe(b Belief, visit bool) Belief {
	fills := max(0, l.Fills-l.Previous.Fills)
	passed := max(0, l.Counter-l.Previous.Counter-fills)
	if visit && l.Buy && fills == 0 {
		passed = max(1, passed)
	}
	passed = min(10, passed)
	if l.Previous.Price <= 0 || fills+passed == 0 {
		return b
	}
	centre := math.Log(float64(l.Previous.Price))
	half := b.width() * .5
	toward, away := max(b.Mu, centre+half), min(b.Mu, centre-half)
	if l.Buy {
		toward, away = min(b.Mu, centre-half), max(b.Mu, centre+half)
	}
	total := b.K + float64(fills+passed)
	return Belief{(b.Mu*b.K + (toward*float64(fills) + away*float64(passed))) / total, min(60, total)}
}
