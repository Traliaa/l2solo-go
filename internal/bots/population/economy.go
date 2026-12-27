// Solo inventory decisions adapted from L2Solo a09aef1 ItemDisposition,
// MarketListingPolicy, NpcSellRules and SellJunk. All inputs are read-only.
package population

import (
	"math"
	"sort"
	"strings"
)

type Recipe struct {
	Output int64
	Inputs Inventory
}

// Loot describes one physical stack or instance. Tradable requires upstream
// source, event, quest, pet, class and custody checks. Zero defaults to keep.
type Loot struct {
	Instance                                                        int64
	Item, Enchant, Grade                                            int
	Kind                                                            string
	Amount, Base, ShopPrice, CraftedPrice                           int64
	Tradable, Equipped, Stackable, NPCOnly, Learnable, MarketRecipe bool
	Market                                                          Valuation
}
type SaleLine struct {
	Instance      int64
	Item, Enchant int
	Amount, Unit  int64
}
type Appraisal struct {
	Ask int64
	SaleLine
	Crafted bool
	Nominal int64
	Action  string
}
type EconomyView struct {
	Trade                                                *TradeView
	Routes                                               *AcquisitionView
	Gear                                                 GearView
	Wishes                                               []Wish         // other goals, excluding the planner's selected gear
	Recipes                                              map[int]Recipe // approved active recipe for each product
	Reserved, Production, PlannedProduction, StarterLoot Inventory
	Loot                                                 []Loot
	AdenaRate, Floor                                     float64
	DecisionPoint                                        string
	Slots, Limit, NewSlots                               int // NewSlots excludes kinds tried last visit
	Retry, Tried                                         bool
}
type EconomyPlan struct {
	Changes     []LineChange
	Bid         *BidOrder
	AskStamps   map[int64]PriceStamp
	Purchase    *Purchase
	List        []SaleLine
	Acquisition Acquisition
	Goal        UpgradeItem
	Budget      Budget
	Keep        Inventory
	Lots        []Appraisal
	Sell        []SaleLine
	Cleanup     string
}

func (e EconomyView) craftReserve(product int, bag Inventory) Inventory {
	out := Inventory{}
	path := map[int]bool{}
	var visit func(int, int64)
	visit = func(id int, batches int64) {
		if path[id] {
			return
		}
		path[id] = true
		for item, count := range e.Recipes[id].Inputs {
			if count <= 0 {
				continue
			}
			need := min(math.MaxInt32, count) * min(math.MaxInt32, batches)
			out[item] = min(math.MaxInt32, out[item]+need)
			missing := need - max(0, bag[item])
			if r, ok := e.Recipes[item]; ok && missing > 0 {
				visit(item, 1+(missing-1)/max(1, r.Output))
			}
		}
		delete(path, id)
	}
	if product > 0 {
		visit(product, 1)
	}
	return out
}

func (e EconomyView) reserves(goal int, s Supplies, k Kit) Inventory {
	keep := e.craftReserve(goal, s.Bag)
	for id, n := range s.Bag {
		keep[id] = max(keep[id]+max(0, e.Production[id], e.PlannedProduction[id]), e.Reserved[id])
		if id == EscapeScroll || id == 1540 || id == k.Shots.ID || id == 5789 || id == 5790 {
			keep[id] = n
		}
	}
	left := k.Potions.Target
	for _, id := range []int{1539, 727, 1061, 1060} {
		if id == 1060 && k.Potions.ID != id {
			continue
		}
		held := min(left, max(0, s.Bag[id]))
		keep[id] = max(keep[id], held)
		left -= held
	}
	return keep
}

func (l Loot) gear() bool {
	return strings.HasPrefix(l.Kind, "Weapon.") || strings.HasPrefix(l.Kind, "Armor.")
}
func (l Loot) npcOnly() bool {
	return l.NPCOnly || l.Kind == "Other.Tattoo" || strings.HasPrefix(l.Kind, "Other.Spellbook") || strings.HasPrefix(l.Kind, "Other.Recipe") && !l.MarketRecipe
}
func (l Loot) eligible() bool {
	if !l.Tradable || l.Equipped || l.Learnable || l.Instance <= 0 || l.Item <= 0 || l.Amount <= 0 || l.Base < 0 || l.Base == 0 && !l.npcOnly() || l.Item == 57 || l.Item == 5789 || l.Item == 5790 || strings.HasPrefix(l.Kind, "Other.Quest") {
		return false
	}
	return l.npcOnly() || l.gear() || strings.HasPrefix(l.Kind, "Other.Material") || l.Kind == "Other.Shot" || strings.HasPrefix(l.Kind, "Other.EnchantScroll") || l.MarketRecipe || l.Item == 1419 || l.Market.MarketOnly
}
func (e EconomyView) appraise(h Hunter, s Supplies, p *EconomyPlan) {
	free := Inventory{}
	seen := map[int64]bool{}
	for id, count := range s.Bag {
		free[id] = count - p.Keep[id]
	}
	for _, l := range e.Loot {
		if seen[l.Instance] || l.Equipped {
			free[l.Item] -= max(0, l.Amount)
		}
		seen[l.Instance] = true
	}
	clear(seen)
	var npcSlots, surplus int64
	stacks := map[int]bool{}
	starter := map[int]bool{}
	for _, l := range e.Loot {
		if l.Item >= 1458 && l.Item <= 1462 {
			l.Market.MarketOnly = true
		}
		if !l.eligible() || seen[l.Instance] || e.Trade != nil && e.Trade.Listed[l.Instance] {
			continue
		}
		seen[l.Instance] = true
		if !starter[l.Item] && !l.npcOnly() && !strings.HasPrefix(l.Kind, "Other.Material") && (!l.gear() || l.Grade >= 2) {
			free[l.Item] -= max(0, e.StarterLoot[l.Item])
			starter[l.Item] = true
		}
		n := min(l.Amount, free[l.Item])
		if n <= 0 {
			continue
		}
		free[l.Item] -= n
		line := SaleLine{l.Instance, l.Item, l.Enchant, n, max(1, l.Base/2)}
		a := Appraisal{SaleLine: line, Crafted: l.Kind == "Other.Shot" && l.CraftedPrice > 0, Nominal: l.nominal(h.ID, e.AdenaRate)}
		if l.npcOnly() && !l.Market.MarketOnly {
			a.Action = "npc"
			a.Nominal = max(a.Nominal, line.Unit)
			if !l.Stackable {
				npcSlots += n
			} else if !stacks[l.Item] {
				npcSlots++
				stacks[l.Item] = true
			}
		} else {
			if e.Trade != nil {
				if f, ok := e.Trade.Forecasts[l.Instance]; ok {
					t := h.trader(s.Rates.HourAdena, p.Budget.MoneyPrice, e.Trade.Horizon)
					var counter int64
					if board := e.Trade.Board; board != nil {
						f.Evidence, counter = board.Knowledge.evidence(h.ID, l.Item, f.Evidence)
					}
					b := f.Evidence.Prior()
					price := f.askWith(b, t, n, line.Unit, askRoll(h.ID, l.Item, e.DecisionPoint))
					if b.K > 0 {
						l.Market.Reference = math.Exp(b.Mu)
					}
					l.Market.Wait, l.Market.Caution = t.Wait, t.Caution
					l.Market.AskKnown = price.Known && !price.NPC
					l.Market.AskPrice, l.Market.AskMoney = float64(price.Price), price.Money
					l.Market.Sold, l.Market.Residual, l.Market.Delay, l.Market.MarketUnits = price.Sold, price.Residual, f.Delay, float64(n)
					if l.Market.AskKnown {
						a.Ask = price.Price
						if e.Trade.Board != nil {
							if p.AskStamps == nil {
								p.AskStamps = map[int64]PriceStamp{}
							}
							p.AskStamps[l.Instance] = PriceStamp{Price: price.Price, Counter: counter, Count: n, Sigma: b.width(), Rival: int64(f.Evidence.Ask)}
						}
					}
				}
			}
			a.Action = l.Market.decide(float64(n), float64(line.Unit), p.Budget.MoneyPrice, dispositionRoll(h.ID, l.Item, e.DecisionPoint))
		}
		if l.gear() && l.Grade < 2 && l.Base <= 50000 && l.Enchant == 0 {
			surplus += n
		}
		p.Lots = append(p.Lots, a)
	}
	sort.SliceStable(p.Lots, func(i, j int) bool {
		a, b := p.Lots[i], p.Lots[j]
		if a.Crafted != b.Crafted {
			return a.Crafted
		}
		if a.Nominal != b.Nominal {
			return a.Nominal > b.Nominal
		}
		return a.Item < b.Item
	})
	for _, a := range p.Lots {
		if a.Action == "npc" {
			p.Sell = append(p.Sell, a.SaleLine)
		} else if e.Trade != nil && a.Action == "list" && a.Ask > 0 && len(p.List) < e.Trade.FreeSlots {
			line := a.SaleLine
			line.Unit = a.Ask
			p.List = append(p.List, line)
		}
	}
	switch {
	case e.Limit > 0 && e.Slots > e.Limit:
		p.Cleanup = "inventory_capacity"
	case npcSlots >= 20:
		p.Cleanup = "npc_only_inventory"
	case e.Retry:
		return
	case len(p.Lots) > 0 && ((!e.Tried && e.Slots >= 40) || (e.Tried && e.NewSlots >= 40)):
		p.Cleanup = "inventory_half_full"
	case e.Slots >= 20 && surplus >= 20:
		p.Cleanup = "market_surplus_inventory"
	}
}

// PlanEconomy never credits expected proceeds. A fresh wallet after each
// successful sale or drop drives both savings and the next acquisition.
func (h Hunter) PlanEconomy(s Supplies, m Market, e EconomyView) EconomyPlan {
	if h.ID <= 0 || h.Level <= 0 {
		return EconomyPlan{}
	}
	_, prices := m.quotes()
	k := s.Kit(h.Level, prices)
	p := EconomyPlan{}
	var evaluate func(UpgradeItem) float64
	var plans map[int]Acquisition
	reserve := k.Reserve
	if e.Routes != nil {
		reserve += min(max(0, s.Wallet-reserve), max(0, e.Routes.Escrow))
		planner := routePlanner{buyer: h.ID, trade: e.Trade, AcquisitionView: e.Routes, recipes: e.Recipes, bag: s.Bag, cash: max(0, s.Wallet-reserve)}
		plans = map[int]Acquisition{}
		evaluate = func(g UpgradeItem) float64 {
			a, cost := planner.plan(g)
			plans[g.ID] = a
			return cost
		}
	}
	p.Goal = h.selectUpgrade(e.Gear, s.Bag, evaluate)
	reserveGoal := p.Goal.ID
	wish := p.Goal.Wish
	if e.Routes != nil {
		p.Acquisition = plans[p.Goal.ID]
		if p.Acquisition.Strategy != "craft" {
			reserveGoal = 0
		}
		q := p.Acquisition.Next.Quote
		if p.Acquisition.Strategy != "market" || q.Wish.Key != "" {
			wish = q.Wish
		}
		if q.Price > 0 && p.Acquisition.Status == "active" {
			wish.Price = q.Price * p.Acquisition.Next.Amount
			if q.Purchase != nil {
				wish.Price = q.Purchase.Cost
				wish.Reserved = 0
			}
		} else {
			wish = Wish{}
		}
	}
	wishes := e.Wishes
	if p.Goal.ID != 0 && wish.Key != "" {
		wishes = append(append([]Wish(nil), wishes...), wish)
	}
	p.Budget = moneyQueue(wishes, s.Wallet, reserve, e.Floor)
	if order := p.Acquisition.Next.Quote.Purchase; order != nil && p.Acquisition.Status == "active" && order.Cost <= max(0, s.Wallet-reserve) {
		if wish.Key == "" && order.Cost <= s.Wallet-p.Budget.Protected {
			p.Purchase = order
			p.Budget.Protected += order.Cost
			p.Budget.Available -= order.Cost
		}
		for _, w := range p.Budget.Queue {
			if wish.Key != "" && w.Key == wish.Key && w.Price == order.Cost && w.Funded {
				p.Purchase = order
				break
			}
		}
	}
	p.Keep = e.reserves(reserveGoal, s, k)
	e.appraise(h, s, &p)
	if e.Trade != nil {
		e.Trade.boardPlan(h, s, &p)
	}
	return p
}
