// ColdCraftingService.readyRecipeFor, requiredCraftCount and craft;
// CraftProfitPolicy.craftableBatches (L2Solo a09aef1).
package population

import "math"

type CraftStation struct {
	ID                  int64
	Recipe              int
	Revision            uint64
	Town                string
	Distance            float64 // same map, world units
	Reachable, Workshop bool
	Fee, MP, MPCost     int64
}

type CraftStack struct {
	Instance            int64
	Item                int
	Amount              int64
	Equipped, Protected bool
}

type CraftOrder struct {
	Station CraftStation
	Product int
	Batches int64
	Inputs  Inventory
}

// readyAt selects the deepest ready recipe with an available station.
// Re-evaluate on arrival, since a provider or ingredient may have changed.
func (p routePlanner) readyAt(id int, stations map[int]CraftStation, path map[int]bool) int {
	st := stations[id]
	available := st.Reachable && st.ID > 0 && st.Recipe > 0
	if path[id] || len(path) > 0 && !available {
		return 0
	}
	inputs := p.inputs(id)
	if len(inputs) == 0 {
		return 0
	}
	path[id] = true
	defer delete(path, id)
	ready := true
	for _, part := range inputs {
		if p.bag[part] >= p.recipes[id].Inputs[part] {
			continue
		}
		ready = false
		if child := p.readyAt(part, stations, path); child != 0 {
			return child
		}
	}
	if ready && available {
		return id
	}
	return 0
}

func (p routePlanner) requiredBatches(id, product int, desired int64, path map[int]bool) int64 {
	if path[id] {
		return 1
	}
	r := p.recipes[id]
	if desired <= 0 {
		return 0
	}
	num := 1 + (desired-1)/max(1, r.Output)
	if id == product {
		return num
	}
	path[id] = true
	defer delete(path, id)
	for _, part := range p.inputs(id) {
		child, ok := p.recipes[part]
		if !ok {
			continue
		}
		n := r.Inputs[part]
		if n > ((1<<53)-1)/num {
			return 0
		}
		need := max(0, n*num-p.bag[part])
		if part == product {
			if need == 0 {
				return 0
			}
			return 1 + (need-1)/max(1, child.Output)
		}
		if count := p.requiredBatches(part, product, need, path); count > 1 {
			return count
		}
	}
	return 1
}

func (p routePlanner) batches(goal, product int, st CraftStation, stacks []CraftStack) int64 {
	desired := max(1, p.recipes[goal].Output) - p.bag[goal]
	count := min(64, p.requiredBatches(goal, product, desired, map[int]bool{}))
	available := Inventory{}
	seen := map[int64]bool{}
	for _, row := range stacks {
		if row.Instance <= 0 || row.Amount <= 0 || row.Equipped || row.Protected || seen[row.Instance] {
			continue
		}
		seen[row.Instance] = true
		available[row.Item] += min(math.MaxInt32, row.Amount)
	}
	if len(p.recipes[product].Inputs) == 0 {
		return 0
	}
	for id, n := range p.recipes[product].Inputs {
		if n <= 0 {
			return 0
		}
		count = min(count, min(available[id], p.bag[id])/n)
	}
	if st.Workshop {
		count = min(count, st.MP/max(1, st.MPCost))
	}
	return max(0, count)
}

func (s SupplyView) craftOrder(goal UpgradeItem) (Command, bool) {
	x, e := s.Execution, s.Economy
	if s.Supplies.Rates.Closed || e == nil || e.Routes == nil {
		return Command{}, false
	}
	p := routePlanner{AcquisitionView: e.Routes, recipes: e.Recipes, bag: s.Supplies.Bag}
	if goal.Grade >= 3 {
		for _, key := range p.Keys[goal.ID] {
			if p.bag[key] < p.recipes[goal.ID].Inputs[key] {
				return Command{}, false
			}
		}
	}
	product := p.readyAt(goal.ID, x.Stations, map[int]bool{})
	if product == 0 {
		return Command{}, false
	}
	st := x.Stations[product]
	if st.Fee < 0 || st.Fee > math.MaxInt32 || !(st.Distance >= 0) || math.IsInf(st.Distance, 0) {
		return Command{}, false
	}
	order := &CraftOrder{Station: st, Product: product}
	cmd := Command{Intent: Intent{Action: "travel_craft"}, Item: product, Town: st.Town, Craft: order}
	if st.Distance > 1200 {
		return cmd, true
	}
	order.Batches = p.batches(goal.ID, product, st, x.Stacks)
	if order.Batches == 0 {
		return Command{}, false
	}
	cmd.Fee = st.Fee * order.Batches
	if cmd.Fee > max(0, s.Supplies.Wallet-max(0, p.Escrow)) {
		return Command{}, false
	}
	order.Inputs = Inventory{}
	for id, n := range p.recipes[product].Inputs {
		order.Inputs[id] = n * order.Batches
	}
	cmd.Action = "craft"
	return cmd, true
}
