// Ordinary solo NPC visit adapted from EconomicValuation.visitPays,
// PurchaseFunding.spendable and NpcRestockPlan.collect (L2Solo a09aef1).
package population

import "math"

type Road struct {
	Known             bool
	Hours, MoneyPrice float64 // travel hours and hours per Adena
	Fee               int64
}

type Offer struct {
	Town   string
	Seller int64 // server instance, not template
	Item   int
	Price  int64
	// Cash protected for other priorities by the current economic decision.
	Protected int64
}
type Line struct {
	Item                  int
	Amount, Price, Wanted int64
	Required              bool
	ValueHours            float64
}
type Basket struct {
	Seller int64
	Lines  []Line
}
type Order struct {
	Town    string
	Baskets []Basket
}

func (o Order) Pays(r Road) bool {
	if !r.Known || r.Fee < 0 || r.Hours < 0 || r.MoneyPrice < 0 || len(o.Baskets) == 0 {
		return false
	}
	if r.Hours == 0 && r.Fee == 0 {
		return true
	}
	road := r.MoneyPrice*float64(r.Fee) + r.Hours
	cost, value := 0.0, 0.0
	for _, b := range o.Baskets {
		for _, l := range b.Lines {
			cash := float64(l.Price) * float64(l.Amount)
			cost += cash
			value += l.ValueHours
			share := min(1, float64(l.Amount)/float64(max(1, l.Wanted)))
			if l.Required && road <= r.MoneyPrice*cash && (share >= 1 || l.ValueHours > (1-share)*road) {
				return true
			}
		}
	}
	return value+r.MoneyPrice*(-cost-float64(r.Fee))-r.Hours > 0
}

type Market struct {
	Town   string
	Offers []Offer
	// Remaining load before the first penalty, after sale, including held kit.
	CarryRoom float64
}

func (m Market) quotes() (map[int]Offer, map[int]int64) {
	selected := map[int]Offer{}
	prices := map[int]int64{}
	for _, q := range m.Offers {
		if q.Town != m.Town || q.Seller <= 0 || q.Price <= 0 || q.Price > math.MaxInt32 || q.Item <= 0 {
			continue
		}
		if prices[q.Item] == 0 || q.Price < prices[q.Item] {
			selected[q.Item] = q
			prices[q.Item] = q.Price
		}
	}
	return selected, prices
}

// Order uses a virtual wallet. Inputs are post-sale facts. The same seller
// receives a single basket, even for nonadjacent funding priorities.
func (s Supplies) Order(level int, m Market) Order {
	o := Order{Town: m.Town}
	if m.Town == "" || s.Wallet <= 0 {
		return o
	}
	quotes, prices := m.quotes()
	kit := s.Kit(level, prices)
	kit.Potions.Held = s.potionCount(kit.Potions.ID)
	cash, room := s.Wallet, m.CarryRoom
	sellers := map[int64]int{}
	for _, row := range []Stock{kit.Potions, kit.Scroll, kit.Shots} {
		q, ok := quotes[row.ID]
		if !ok || row.Target <= row.Held {
			continue
		}
		wanted := row.Target - row.Held
		if row.ID == kit.Shots.ID && s.Mass[row.ID] > 0 {
			wanted = min(wanted, int64(math.Floor(max(0, room)/s.Mass[row.ID])))
		}
		// Only the missing refill can draw on survival funds.
		list := s.ListPrice[row.ID]
		if list <= 0 {
			list = q.Price
		}
		refill := max(0, row.Refill-row.Held)
		cost := refill * q.Price
		share := refill * min(q.Price, list)
		free := cash - min(cash, max(0, q.Protected))
		available := max(cost, free+min(cash-free, share))
		amount := min(wanted, min(cash, available)/q.Price)
		if amount <= 0 {
			continue
		}
		index, seen := sellers[q.Seller]
		if !seen {
			index = len(o.Baskets)
			sellers[q.Seller] = index
			o.Baskets = append(o.Baskets, Basket{Seller: q.Seller})
		}
		line := Line{row.ID, amount, q.Price, wanted, row.Held < row.Line && row.Refill > 0, float64(amount) * row.Benefit}
		o.Baskets[index].Lines = append(o.Baskets[index].Lines, line)
		cash -= amount * q.Price
		room -= float64(amount) * max(0, s.Mass[row.ID])
	}
	return o
}
