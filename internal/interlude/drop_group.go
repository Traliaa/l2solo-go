package interlude

import (
	"cmp"
	"slices"
)

func dropLevelChance(diff, id int32) float64 {
	lo, hi := int32(5), int32(10)
	if id == 57 {
		lo, hi = 8, 15
	}
	gap := min(hi, max(lo, diff))
	return 100 - 90*float64(gap-lo)/float64(hi-lo)
}

// NpcData sorts each group stably. Templates are shared between spawns,
// so never sort the pack's XML/JSON slices in place.
func (g dropGroup) orderedItems() []dropEntry {
	byChance := func(a, b dropEntry) int { return cmp.Compare(a.Chance, b.Chance) }
	if slices.IsSortedFunc(g.Items, byChance) {
		return g.Items
	}
	items := slices.Clone(g.Items)
	slices.SortStableFunc(items, byChance)
	return items
}

// NpcTemplate.calculateGroupDrops, x1. The next eligible roll temporarily
// evicts the oldest random reward. Restore it if nothing takes its slot.
// Guaranteed rewards neither consume a slot nor replace a pending reward.
func (d *npcData) rollGroups(level int32, random func() float64) []dropEntry {
	limit := 2
	if d.Type == "RaidBoss" || d.Type == "GrandBoss" {
		limit = 7
	}
	var drops []dropEntry
	var indices [7]int
	slots := indices[:0]
	var cached dropEntry
	for _, group := range d.Groups {
		var total float64
		for _, item := range group.orderedItems() {
			total += item.Chance
			chance := total * (group.Chance / 100)
			if len(slots) == limit && chance < 100 {
				index := slots[0]
				cached = drops[index]
				drops = slices.Delete(drops, index, index+1)
				slots = slices.Delete(slots, 0, 1)
				for i := range slots {
					slots[i]--
				}
			}
			if random()*100 > dropLevelChance(level-d.Level, item.ID) || random()*100 >= chance {
				continue
			}
			if chance < 100 {
				slots = append(slots, len(drops))
				cached = dropEntry{}
			}
			drops = append(drops, item)
			break
		}
	}
	if cached.ID != 0 {
		drops = append(drops, cached)
	}
	return drops
}
