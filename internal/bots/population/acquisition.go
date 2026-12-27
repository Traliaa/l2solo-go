// Adapted from L2Solo a09aef1 GearAcquisitionPlanner. Ordinary solo routes
// with a prepared atlas, landed quotes and approved station recipes.
package population

import (
	"math"
	"slices"
)

type GearQuote struct {
	Purchase         *Purchase
	Town, SourceType string
	Price, Count     int64
	Wish             Wish // optional funding facts for this item and quantity
}

type DropSource struct {
	Spot                  string
	NPC                   int
	Yield                 float64
	Unsafe, RequiresParty bool
}

type AcquisitionView struct {
	AdenaPerKill float64
	Escrow       int64
	Offers       map[int]GearQuote
	Drops        map[int]DropSource // best eligible source per item
	InputOrder   map[int][]int      // canonical recipe order for equal efforts
	Keys         map[int][]int      // canonical key part and recipe item, B and higher
}

type AcquisitionStep struct {
	Item          int
	Amount, Total int64
	Drop          DropSource
	Quote         GearQuote
}
type Acquisition struct {
	Status, Strategy              string
	Next                          AcquisitionStep
	RequiresParty                 bool
	ExpectedKills, ExpectedEffort float64
	Component                     int
}

type routePlanner struct {
	buyer int64
	trade *TradeView
	*AcquisitionView
	recipes map[int]Recipe
	bag     Inventory
	cash    int64
}
type gearRoute struct {
	AcquisitionStep
	effort float64
}

func (p routePlanner) inputs(id int) []int {
	inputs := p.recipes[id].Inputs
	ids := make([]int, 0, len(inputs))
	for item, n := range inputs {
		if n > 0 {
			ids = append(ids, item)
		}
	}
	slices.Sort(ids)
	order := p.InputOrder[id]
	if len(order) > 0 {
		slices.SortStableFunc(ids, func(a, b int) int {
			i, j := slices.Index(order, a), slices.Index(order, b)
			if i < 0 {
				i = len(order)
			}
			if j < 0 {
				j = len(order)
			}
			return i - j
		})
	}
	return ids
}

func (p routePlanner) drop(id int, n int64) gearRoute {
	d := p.Drops[id]
	if d.Spot == "" || d.NPC <= 0 || !(d.Yield > 0) || math.IsInf(d.Yield, 0) {
		return gearRoute{effort: math.Inf(1)}
	}
	cost := 1 / max(d.Yield, .000001)
	if d.Unsafe || d.RequiresParty {
		cost *= 1.35
	}
	return gearRoute{AcquisitionStep{Item: id, Amount: n, Total: p.bag[id] + n, Drop: d}, cost * float64(n)}
}
func (p routePlanner) quote(id int, n int64) gearRoute {
	q := p.Offers[id]
	if p.trade != nil {
		if book, ok := p.trade.Books[id]; ok {
			order := book.Cheapest(p.buyer, id, n, p.cash)
			if !order.Whole && p.cash < math.MaxInt32 {
				// Keep the full future cost as a savings goal if no town fills it now.
				order = book.Cheapest(p.buyer, id, n, math.MaxInt32)
			}
			if !order.Whole {
				return gearRoute{effort: math.Inf(1)}
			}
			// Use the dearest unit as ceiling. Funding uses the exact mixed order.
			top := order.NPCPrice
			for _, fill := range order.Lines {
				top = max(top, fill.Line.Price)
			}
			q = GearQuote{Price: top, Count: n, SourceType: "market", Town: order.Town, Purchase: &order, Wish: book.Wish}
		}
	}
	if q.Price <= 0 || q.Price > math.MaxInt32 || n <= 0 || n > math.MaxInt32 || q.SourceType != "npc" && q.Count < n {
		return gearRoute{effort: math.Inf(1)}
	}
	cost := q.Price * n
	if q.Purchase != nil {
		cost = q.Purchase.Cost
	}
	effort := math.Inf(1)
	if cost <= p.cash {
		effort = 4
	} else if p.AdenaPerKill > 0 && !math.IsInf(p.AdenaPerKill, 1) {
		effort = float64(cost) / p.AdenaPerKill
	}
	return gearRoute{AcquisitionStep{Item: id, Amount: n, Total: p.bag[id] + n, Quote: q}, effort}
}

// Prefer a complete market lot. Otherwise compare a drop with the entire
// component tree. A broken branch invalidates only that recipe.
func (p routePlanner) material(id int, n int64, path map[int]bool) gearRoute {
	if path[id] {
		return gearRoute{effort: math.Inf(1)}
	}
	if q := p.quote(id, n); !math.IsInf(q.effort, 1) {
		return q
	}
	direct := p.drop(id, n)
	inputs := p.inputs(id)
	if len(inputs) == 0 {
		return direct
	}
	path[id] = true
	defer delete(path, id)
	r := p.recipes[id]
	batches := 1 + (n-1)/max(1, r.Output)
	effort := 8.0
	next := gearRoute{AcquisitionStep: AcquisitionStep{Item: id, Amount: n}}
	for _, item := range inputs {
		count := r.Inputs[item]
		if count > math.MaxInt32/batches {
			return direct
		}
		missing := count*batches - p.bag[item]
		if missing <= 0 {
			continue
		}
		child := p.material(item, missing, path)
		if math.IsInf(child.effort, 1) {
			return direct
		}
		effort += child.effort
		if child.effort > next.effort {
			next = child
		}
	}
	if direct.effort <= effort {
		return direct
	}
	next.effort = effort
	return next
}

func (p routePlanner) readyComponent(id int, path map[int]bool) int {
	if path[id] {
		return 0
	}
	path[id] = true
	defer delete(path, id)
	for _, item := range p.inputs(id) {
		if p.bag[item] >= p.recipes[id].Inputs[item] || path[item] {
			continue
		}
		parts := p.inputs(item)
		if len(parts) == 0 {
			continue
		}
		ready := true
		for _, part := range parts {
			if p.bag[part] < p.recipes[item].Inputs[part] {
				ready = false
				break
			}
		}
		if ready {
			return item
		}
		if sub := p.readyComponent(item, path); sub != 0 {
			return sub
		}
	}
	return 0
}

func (p routePlanner) craft(g UpgradeItem) (gearRoute, bool) {
	inputs := p.inputs(g.ID)
	if g.Grade == 0 || len(inputs) == 0 {
		return gearRoute{effort: math.Inf(1)}, false
	}
	var next gearRoute
	total := 0.0
	keyMissing := false
	for _, item := range inputs {
		missing := p.recipes[g.ID].Inputs[item] - p.bag[item]
		if missing <= 0 {
			continue
		}
		source := p.material(item, missing, map[int]bool{})
		total += source.effort
		key := g.Grade >= 3 && slices.Contains(p.Keys[g.ID], item)
		if key && !keyMissing || key == keyMissing && source.effort > next.effort {
			next = source
		}
		keyMissing = keyMissing || key
	}
	next.effort = total
	return next, keyMissing
}

// candidateEffort adds eight kills per station operation. rawPlanFor
// compares the final recipe's missing inputs without that last overhead.
func (p routePlanner) plan(g UpgradeItem) (Acquisition, float64) {
	direct, market := p.drop(g.ID, 1), p.quote(g.ID, 1)
	craft, keyMissing := p.craft(g)
	effort := min(direct.effort, market.effort, craft.effort+8)
	a := Acquisition{Status: "active"}
	if math.IsInf(effort, 1) {
		return Acquisition{Status: "blocked", Strategy: "none"}, effort
	}
	craftFirst := g.Grade >= 3 && !math.IsInf(craft.effort, 1)
	buyCost := math.Inf(1)
	if market.Item != 0 && p.AdenaPerKill > 0 && !math.IsInf(p.AdenaPerKill, 1) {
		buyCost = float64(market.Quote.Price) / p.AdenaPerKill
	}
	switch {
	case market.Item != 0 && (g.Grade >= 2 && market.Quote.Price <= p.cash || !craftFirst && buyCost <= min(direct.effort, craft.effort)):
		a.Strategy, a.Next = "market", market.AcquisitionStep
		if g.Grade == 0 && !math.IsInf(buyCost, 1) {
			a.ExpectedKills = math.Ceil(buyCost)
		}
	case direct.Item != 0 && (math.IsInf(craft.effort, 1) || !craftFirst && !direct.Drop.Unsafe && !direct.Drop.RequiresParty && direct.effort <= craft.effort*.8):
		a.Strategy, a.Next = "direct_drop", direct.AcquisitionStep
		a.ExpectedKills = math.Ceil(1 / max(direct.Drop.Yield, .000001))
		a.ExpectedEffort = math.Ceil(direct.effort)
	default:
		a.Strategy, a.Next = "craft", craft.AcquisitionStep
		a.ExpectedKills = math.Ceil(craft.effort)
		a.ExpectedEffort = a.ExpectedKills
		if craft.Item == 0 {
			a.Status = "ready_to_craft"
		} else if !keyMissing {
			a.Component = p.readyComponent(g.ID, map[int]bool{})
			if a.Component != 0 {
				a.Status = "component_ready"
			}
		}
	}
	a.RequiresParty = a.Status == "active" && a.Next.Drop.RequiresParty
	return a, effort
}
