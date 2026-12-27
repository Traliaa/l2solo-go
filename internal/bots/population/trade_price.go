// L2Solo a09aef1 PriceBelief.prior and PriceDecision. This branch uses
// one ordinary demand forecast, without conditional meetings.
package population

import (
	"fmt"
	"math"
)

// Evidence excludes the actor's own book. Index is a log price adjustment.
// Bias is the personal error already resolved by the learning service.
type Evidence struct {
	Median, Deals, Ask, Bid, First, Demand, Bias float64
	Index                                        *float64
}
type Belief struct{ Mu, K float64 }

func (e Evidence) Prior() Belief {
	var sum, k float64
	add := func(price, w float64) {
		if price > 0 && w > 0 && !math.IsInf(price, 0) {
			sum += math.Log(price) * w
			k += w
		}
	}
	add(e.Median, min(10, e.Deals))
	add(e.Ask, 1)
	add(e.Bid, 1)
	if e.First > 0 && e.Index != nil {
		sum += (math.Log(e.First) + *e.Index) * .5
		k += .5
	}
	add(e.Demand, .3)
	add(e.First, .3)
	if k == 0 || !(e.Bias > -1) {
		return Belief{}
	}
	return Belief{sum/k + math.Log1p(e.Bias), k}
}
func (b Belief) width() float64 { return .6 / math.Sqrt(1+b.K) }

type Rival struct {
	Landed float64
	Units  int64
}
type Forecast struct {
	Evidence                                Evidence
	Known                                   bool
	Demand, Delay, OwnTrip, NPCLanded, Keep float64
	Rivals                                  []Rival
	Current                                 int64
}
type Trader struct{ Wait, Assertiveness, Caution float64 }

func (h Hunter) trader(hour, money, horizon float64) Trader {
	traits := Traits{Commitment: .5, Assertiveness: .5, Caution: .5}
	if h.Persona != nil {
		traits = *h.Persona
	}
	wait := 0.0
	if horizon > 0 {
		wait = max(0, hour) * max(0, money) / horizon * (1.5 - traits.Commitment)
	}
	return Trader{wait, traits.Assertiveness, traits.Caution}
}

func probability(z float64) float64 {
	t := 1 / (1 + .3275911*math.Abs(z)/math.Sqrt2)
	tail := (((((1.061405429*t-1.453152027)*t)+1.421413741)*t-.284496736)*t + .254829592) * t * math.Exp(-z*z/2)
	if z >= 0 {
		return 1 - tail/2
	}
	return tail / 2
}

type PriceChoice struct {
	Price                        int64
	Value, Money, Sold, Residual float64
	NPC, Known                   bool
}

func (b Belief) grid() []int64 {
	var prices []int64
	if b.K <= 0 {
		return nil
	}
	for i := 0; i < 19; i++ {
		v := math.Round(math.Exp(b.Mu + (-2+float64(i)*.25)*b.width()))
		if !(v <= math.MaxInt32) {
			continue
		}
		price := max(1, int64(v))
		if len(prices) == 0 || prices[len(prices)-1] != price {
			prices = append(prices, price)
		}
	}
	return prices
}
func choosePrice(rows []PriceChoice, standing PriceChoice, base, roll float64) PriceChoice {
	if len(rows) == 0 {
		return PriceChoice{}
	}
	best := rows[0].Value
	for _, c := range rows {
		best = max(best, c.Value)
	}
	floor := best - .02*math.Abs(best-base)
	if standing.Price > 0 && standing.Value >= floor {
		return standing
	}
	total := 0.0
	for _, c := range rows {
		if c.Value >= floor {
			total += c.Value - floor + 1e-9
		}
	}
	left := roll * total
	var last PriceChoice
	for _, c := range rows {
		if c.Value < floor {
			continue
		}
		left -= c.Value - floor + 1e-9
		if left <= 0 {
			return c
		}
		last = c
	}
	return last
}

func (f Forecast) Ask(t Trader, units, buyback int64, roll float64) PriceChoice {
	return f.askWith(f.Evidence.Prior(), t, units, buyback, roll)
}
func (f Forecast) askWith(b Belief, t Trader, units, buyback int64, roll float64) PriceChoice {
	if b.K == 0 || !f.Known || units < 1 || f.Demand < 0 || f.Delay < 0 || f.OwnTrip < 0 || t.Wait < 0 {
		return PriceChoice{Price: max(f.Current, buyback), NPC: f.Current <= buyback}
	}
	ref := math.Exp(b.Mu)
	utility := func(price float64) float64 {
		if price >= ref {
			return price
		}
		return ref + (1+t.Caution)*(price-ref)
	}
	keep := max(f.Keep, float64(buyback))
	base, npc := utility(keep), utility(float64(buyback))
	width := b.width()
	centre := b.Mu + (t.Assertiveness-.5)*width
	discount := math.Exp(-t.Wait * f.Delay)
	at := func(price int64) PriceChoice {
		p, n := float64(price), float64(units)
		landed := p + f.OwnTrip
		wants := 1 - probability((math.Log(p)-centre)/width)
		if f.NPCLanded > 0 {
			wants *= 1 - probability(math.Log(landed/f.NPCLanded)/.08)
		}
		ahead := 0.0
		for _, r := range f.Rivals {
			if r.Landed < landed {
				ahead += float64(max(0, r.Units))
			}
		}
		sold := min(n, max(0, f.Demand*wants-ahead))
		left := n - sold
		return PriceChoice{Price: price, Value: (sold*utility(p)*discount + left*base) / n, Money: (sold*p*discount + left*keep) / n, Sold: sold, Residual: left, Known: true}
	}
	var rows []PriceChoice
	var current PriceChoice
	best := npc
	for _, price := range b.grid() {
		if price <= buyback {
			continue
		}
		c := at(price)
		best = max(best, c.Value)
		rows = append(rows, c)
	}
	if best <= npc {
		return PriceChoice{Price: buyback, Value: npc, Money: float64(buyback), NPC: true, Known: true}
	}
	if f.Current > buyback && f.Current <= math.MaxInt32 {
		current = at(f.Current)
	}
	return choosePrice(rows, current, base, roll)
}

type BidTerms struct {
	Units, Lot, Cap, Current int64
	PurchaseCap              *float64
	Worth, BuyersPerHour     float64
}

func (b Belief) Bid(t Trader, d BidTerms, roll float64) PriceChoice {
	if b.K <= 0 || d.Units <= 0 || d.Lot <= 0 {
		return PriceChoice{}
	}
	cap := min(d.Cap, int64(math.MaxInt32))
	if d.PurchaseCap != nil {
		cap = int64(math.Floor(min(float64(cap), *d.PurchaseCap)))
	}
	centre := b.Mu - (t.Assertiveness-.5)*b.width()
	ref := math.Exp(b.Mu)
	deals := math.Ceil(float64(d.Units) / float64(d.Lot))
	at := func(price int64) PriceChoice {
		if price <= 0 || price > cap {
			return PriceChoice{}
		}
		p := float64(price)
		accepts := probability((math.Log(p) - centre) / b.width())
		if p > ref {
			p = ref + (1+t.Caution)*(p-ref)
		}
		gain := d.Worth - p
		if !(gain > 0 && accepts > 0) {
			return PriceChoice{}
		}
		value := gain * accepts
		if rate := d.BuyersPerHour * accepts; rate > 0 {
			value = gain * math.Exp(-t.Wait*(deals+1)/2/rate)
		}
		return PriceChoice{Price: price, Value: value, Known: true}
	}
	var rows []PriceChoice
	prices := b.grid()
	for _, p := range prices {
		if c := at(p); c.Known {
			rows = append(rows, c)
		}
	}
	if d.PurchaseCap != nil && (len(rows) == 0 || rows[len(rows)-1].Price != cap) {
		if c := at(cap); c.Known {
			rows = append(rows, c)
		}
	}
	return choosePrice(rows, at(d.Current), 0, roll)
}

func askRoll(actor int64, item int, point string) float64 {
	return priceRoll(fmt.Sprintf("dispose:%d:%d:%s:ask", actor, item, point))
}
