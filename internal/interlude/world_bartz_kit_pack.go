package interlude

import (
	"cmp"
	"slices"

	pop "l2solo/internal/bots/population"
)

// Headroom to inventoryPressure, including equipped and stacked items.
func (s *play) kitRoom() (int, int64) {
	limit := 80
	if dwarfCraftLimit(s.selected.ClassID) > 0 {
		limit = 100
	}
	weight := (int64(s.base().maxLoad)*4 + 4) / 5
	for _, v := range s.bag() {
		weight -= int64(v.Quantity) * int64(v.def.weight)
	}
	return limit - 5 - len(s.bag()), weight
}

// PackCare only narrows the existing CT0 sale pool. Keep one ordinary
// spare of each template even if an enchanted copy is also in the bag.
func (s *play) kitSpares() map[int32]int32 {
	spare := map[int32]int32{}
	for _, v := range s.bag() {
		if v.EquippedSlot >= 0 || v.CharacterID != s.selected.ObjectID || v.EnchantLevel != 0 || v.Quantity != 1 || v.ObjectID <= 0 || v.ObjectID == s.petControl || v.def.temporary {
			continue
		}
		if id := spare[v.ItemID]; id == 0 || v.ObjectID < id {
			spare[v.ItemID] = v.ObjectID
		}
	}
	return spare
}

// Called only after disposable has excluded consumables, quest items,
// future grades, crafting inputs and protected or enchanted instances.
func kitSurplus(v held, spare map[int32]int32) bool {
	d := v.def
	return spare[v.ItemID] > 0 && spare[v.ItemID] != v.ObjectID &&
		!d.temporary && d.price <= 5000 && d.shotSkill == 0 && d.petLevel == 0 &&
		v.ItemID != 57 && v.ItemID != 5575 && v.ItemID != 736 && v.ItemID != 3031 &&
		v.ItemID != 1876 && v.ItemID != 1878 && v.ItemID != 1345
}

// Sell the cheapest eligible duplicates first. Stop as soon as the
// projected bag has ten free slots and is below the weight threshold.
func (s *play) limitKitSale(plan *pop.EconomyPlan) {
	slots, weight := s.kitRoom()
	if s.count(57) == 0 {
		slots-- // proceeds need a stack
	}
	slices.SortFunc(plan.Sell, func(a, b pop.SaleLine) int {
		return cmp.Or(cmp.Compare(a.Unit, b.Unit), cmp.Compare(a.Instance, b.Instance))
	})
	for i, line := range plan.Sell {
		if i >= 5 || slots >= 5 && (weight > 0 || s.base().maxLoad <= 0) {
			plan.Sell = plan.Sell[:i]
			break
		}
		slots++
		weight += int64(s.game.defs[int32(line.Item)].weight)
	}
}
