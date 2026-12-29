// L2Solo ItemDisposition.priceFor, MarketPricing.disposition (ordinary
// market, no standing orders), PriceDecision.chooseByValue and TendencyRoll.
package population

import (
	"fmt"
	"math"
)

// Valuation is a prepared market snapshot, with no access to other bots.
type Valuation struct {
	Reference, Useful, Caution, Wait                       float64
	Room, MarketOnly, AskKnown                             bool
	AskPrice, AskMoney, Sold, Residual, Delay, MarketUnits float64
}

func (l Loot) nominal(actor int64, rate float64) int64 {
	if l.Base <= 0 {
		return 0
	}
	if l.CraftedPrice > 0 && l.Kind == "Other.Shot" {
		return l.CraftedPrice
	}
	if rate == 0 {
		rate = 1
	}
	base := min(float64(math.MaxInt32), max(1, math.Floor(float64(l.Base)*max(.01, rate))))
	if l.Enchant == 0 && l.ShopPrice > 0 {
		base = min(base, float64(l.ShopPrice))
	}
	percent := 70 + (actor%21*31+int64(l.Item%21)*17)%21
	return max(1, int64(base*(float64(percent)/100)))
}

func dispositionRoll(actor int64, item int, point string) float64 {
	return priceRoll(fmt.Sprintf("dispose:%d:%d:%s", actor, item, point))
}
func priceRoll(key string) float64 {
	h := uint32(2166136261)
	for _, r := range key {
		if r > 0xffff {
			r = 0xd800 + ((r - 0x10000) >> 10)
		}
		h = (h ^ uint32(r)) * 16777619
	}
	h += 0x6D2B79F5
	t := (h ^ (h >> 15)) * (1 | h)
	t ^= t + (t^(t>>7))*(61|t)
	return float64(t^(t>>14)) / 4294967296
}
func (v Valuation) decide(n, npc, money, roll float64) string {
	if !(v.Reference > 0) || money < 0 {
		return "keep"
	}
	type option struct {
		action string
		value  float64
	}
	var options []option
	best := math.Inf(-1)
	add := func(action string, returns, price, count float64) {
		loss := max(0, v.Reference-price) * count * v.Caution * money
		value := money*(returns-v.Reference*n) - loss
		if math.IsInf(value, 0) || math.IsNaN(value) {
			return
		}
		options = append(options, option{action, value})
		best = max(best, value)
	}
	if !v.MarketOnly {
		add("npc", npc*n, npc, n)
	}
	if v.Room {
		useful := v.Useful
		if useful <= 0 {
			useful = npc
		}
		add("keep", useful*n, 0, 0)
	}
	if v.AskKnown && v.AskMoney > npc && v.MarketUnits > 0 {
		share := n / v.MarketUnits
		add("list", max(0, v.Sold*v.AskPrice*share)*math.Exp(-v.Wait*v.Delay)+max(0, v.Residual*npc*share), v.AskPrice, v.Sold*share)
	}
	floor := best - .02*math.Abs(best)
	near, total := 0.0, 0.0
	for _, o := range options {
		if o.value >= floor {
			near += o.value - floor + 1e-9
		}
	}
	for i, o := range options {
		weight := .02 * near
		if o.value >= floor {
			weight = o.value - floor + 1e-9
		}
		options[i].value = weight
		total += weight
	}
	roll *= total
	for _, o := range options {
		roll -= o.value
		if roll <= 0 {
			return o.action
		}
	}
	return "keep"
}

// SpotIncomeBias applies the neutral understanding default from C4
// SpotEconomics and TendencyRoll. Only forecasts, never actual rewards.
func SpotIncomeBias(actor, spot int32, kills int, halfLife float64) float64 {
	if halfLife <= 0 {
		return 1
	}
	spread := .03 + .25*(1-.3)*math.Exp2(-float64(max(0, kills))/halfLife)
	return 1 + spread*(2*priceRoll(fmt.Sprintf("spot-income:%d:%d", actor, spot))-1)
}
