package siegepreview

import (
	"math"
	"slices"
)

// Prices in NpcShopBuyLists before the 1.2 multiplier. NPC prices are rate independent.
var petStock = [][2]int{
	{7582, 100}, {2505, 14000}, {3439, 34000}, {3902, 61000}, {3903, 100000}, {3904, 160000}, {3905, 240000}, {3906, 350000},
	{2506, 7000}, {3891, 18000}, {3892, 32000}, {3893, 55000}, {3894, 87000}, {3895, 130000}, {3896, 200000},
	{2515, 100}, {3920, 310000}, {3921, 420000}, {3922, 570000}, {3923, 760000}, {3913, 310000}, {3914, 420000}, {3915, 570000}, {3916, 760000},
	{4038, 150}, {5168, 200}, {5170, 1600000}, {5176, 1600000}, {5171, 2300000}, {5177, 2300000}, {5182, 2300000}, {5187, 2300000},
	{5172, 3400000}, {5178, 3400000}, {5183, 3400000}, {5188, 3400000},
	{5173, 4900000}, {5179, 4900000}, {5184, 4900000}, {5189, 4900000}, {5174, 7300000}, {5180, 7300000}, {5185, 7300000}, {5190, 7300000},
	{5175, 10000000}, {5181, 10000000}, {5186, 10000000}, {5191, 10000000},
}

func petPrice(npc, item int) int64 {
	switch npc {
	case 7731, 7827, 7828, 7829, 7830, 7831, 7869:
	default:
		return 0
	}
	for i, line := range petStock {
		if i >= 36 && npc != 7829 {
			break
		}
		if line[0] == item {
			return int64(line[1]) * 12 / 10
		}
	}
	return 0
}
func petFood(id int) int {
	switch id {
	case 12077, 12564:
		return 2515
	case 12311, 12312, 12313:
		return 4038
	case 12526, 12527, 12528:
		return 5168
	case 12780, 12781, 12782:
		return 7582
	}
	return 0
}

type petPurchase struct {
	item, count int
	cost        int64
	food        bool
}

func (a *Academy) purchase(u *Fighter, npc int) petPurchase {
	p, plan := u.Companion, u.PetPlan
	var best petPurchase
	if p == nil || p.Progress == nil || p.HP <= 0 || plan == nil || plan.Reserve < 0 || plan.Adena <= plan.Reserve {
		return best
	}
	budget := plan.Adena - plan.Reserve
	id := petFood(p.Stats.NPCID)
	price := petPrice(npc, id)
	if price == 0 {
		return best
	}
	stock := p.Food[id]
	if id == 5168 {
		stock += p.Food[5169] + u.MountFood[5168] + u.MountFood[5169]
	}
	if n := min(int64(plan.FoodTarget-stock), budget/price); n > 0 {
		return petPurchase{id, int(n), price * n, true}
	}
	if !plan.Upgrade || len(p.Progress.Inventory) >= 80 {
		return best
	}
	score := func(g petGear) float64 { return g.Stats.PAtk + g.Stats.MAtk + g.Stats.PDef + g.Stats.MDef }
	high := map[string]float64{}
	for _, k := range p.Progress.Inventory {
		g := a.gear[k]
		if g.Category == petCategory(p.Stats.NPCID) {
			high[g.Slot] = max(high[g.Slot], score(g))
		}
	}
	gain := 0.
	for _, row := range petStock {
		k := row[0]
		g, ok := a.gear[k]
		if !ok || g.Category != petCategory(p.Stats.NPCID) || shareOfOwner(p.Stats.NPCID) > 0 || slices.Contains(p.Progress.Inventory, k) {
			continue
		}
		cost := petPrice(npc, k)
		if cost <= 0 || cost > budget {
			continue
		}
		if d := score(g) - high[g.Slot]; d > gain {
			gain = d
			best = petPurchase{k, 1, cost, false}
		}
	}
	return best
}
func (e *encounter) shopPet(c *combatant) bool {
	var seller int
	nearest := math.Inf(1)
	for _, id := range []int{7731, 7827, 7828, 7829, 7830, 7831, 7869} {
		pos, ok := e.petStop(c, id)
		if !ok || e.academy.purchase(c.Fighter, id).count == 0 {
			continue
		}
		if d := distance(c.Actor.Position, pos); d < nearest {
			nearest, seller = d, id
		}
	}
	if seller == 0 {
		return false
	}
	if c.riding() {
		if c.Companion.Feed*100 < c.Companion.Stats.MaxFeed*55 {
			return false
		}
		e.dismount(c)
	}
	if !e.visitWithReserve(c, seller, e.academy.purchase(c.Fighter, seller).cost) {
		return true
	}
	buy := e.academy.purchase(c.Fighter, seller)
	if buy.count <= 0 {
		return false
	}
	p := c.Companion
	c.PetPlan.Adena -= buy.cost
	if buy.food {
		if p.Food == nil {
			p.Food = map[int]int{}
		}
		if buy.item == 5168 {
			if c.MountFood == nil {
				c.MountFood = map[int]int{}
			}
			c.MountFood[buy.item] += buy.count / 2
			buy.count -= buy.count / 2
		}
		p.Food[buy.item] += buy.count
	} else {
		p.Progress.Inventory = append(p.Progress.Inventory, buy.item)
		e.academy.equipPet(p)
	}
	e.events = append(e.events, CombatEvent{"pet_purchase", c.id, int64(buy.item), buy.cost})
	return true
}
