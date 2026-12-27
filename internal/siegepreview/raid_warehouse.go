package siegepreview

import (
	pop "l2solo/internal/bots/population"
	"math"
	"slices"
)

func epicJewel(id int) bool { return id >= 6656 && id <= 6662 }

func (e *encounter) depositRaid(w *RaidStore, c *combatant, g *Guard, d RaidDrop) int {
	id := d.Item
	if id == 57 {
		return 0
	}
	stored := int64(d.Count)
	if !epicJewel(id) {
		if c.Bag != nil && c.Bag.Target == id {
			return 0
		}
		stock := pop.ClanStock{Stored: w.Stock, Demand: w.Demand, Resources: w.Resources}
		rows := stock.Deposits([]pop.Loot{{Instance: 1, Item: id, Amount: stored, Kind: e.regions.boss.items[id].Kind}})
		if len(rows) == 0 {
			return 0
		}
		stored = rows[0].Amount
	}
	if !w.add(id, stored) {
		return 0
	}
	e.events = append(e.events, CombatEvent{"raid_deposit", c.id, int64(id), stored})
	d.Count = int(stored)
	if epicJewel(id) {
		for d.Count > 0 {
			to := e.issueJewel(c.raid, w, id, &g.Unit.Actor.Position)
			if to == nil {
				break
			}
			issued := d
			issued.Count = 1
			issued.Recipient = to.id
			c.raid.Drops = append(c.raid.Drops, issued)
			d.Count--
		}
	}
	if d.Count > 0 {
		c.raid.Drops = append(c.raid.Drops, d)
	}
	return int(stored)
}

func (e *encounter) equipStored(p *RaidPlan, w *RaidStore) {
	for _, id := range []int{6660, 6661, 6662, 6656, 6657, 6658, 6659} {
		for w.free(id) > 0 {
			if e.issueJewel(p, w, id, nil) == nil {
				break
			}
		}
	}
}

func gearRank(rank string) int {
	return max(0, slices.Index([]string{"none", "d", "c", "b", "a", "s"}, rank))
}
func jewelSlot(n int) int {
	switch n {
	case 2:
		return 1
	case 5:
		return 4
	}
	return n
}

// ClanEquipmentPolicy weights grade debt, represented slots, role and
// readiness. A positive M.Def improvement is required before ranking.
func (b bossData) jewelPriority(a *combatant, id int) (int, int) {
	item := b.items[id]
	rank := gearRank(item.Rank)
	if item.Kind != "Armor.Jewel" || item.Stats.MDef <= 0 || a.member.Level < []int{1, 20, 40, 52, 61, 76}[rank] {
		return -1, -1
	}
	strength, best, count, replace := 0, 0, 0, -1
	weakest := math.Inf(1)
	ready := 0
	weapon := false
	if bag := a.Bag; bag != nil {
		if bag.Items[id] > 0 {
			return -1, -1
		}
		if bag.Target == id {
			ready = 8
		}
		for i, key := range bag.Equipped {
			if key == id {
				return -1, -1
			}
			v := b.items[key]
			if v.Slot == 7 || v.Slot == 14 {
				weapon = true
			}
			n := gearRank(v.Rank)
			strength += n
			if jewelSlot(v.Slot) != jewelSlot(item.Slot) {
				continue
			}
			count++
			best = max(n, best)
			if v.Stats.MDef < weakest {
				weakest, replace = v.Stats.MDef, i
			}
		}
	}
	capacity := 2
	if item.Slot == 3 {
		capacity = 1
	}
	if count > capacity || count == capacity && weakest >= item.Stats.MDef {
		return -1, -1
	}
	if count < capacity {
		replace = -1
	}
	if !weapon {
		strength += gearRank(a.Weapon.Rank)
	}
	score := max(1, rank-best)*100 + max(0, max(1, rank)*8-strength)*5 + ready
	if count == 0 {
		score += 20
	}
	switch a.role() {
	case "tank":
		score += 45
	case "healer":
		score += 40
	case "buffer":
		score += 20
	case "crafter", "spoiler":
		score += 4
	case "dps", "mage", "archer", "dagger", "":
		score += 8
	}
	return score, replace
}

func (e *encounter) issueJewel(p *RaidPlan, w *RaidStore, id int, origin *Point) *combatant {
	if w.free(id) <= 0 {
		return nil
	}
	b := e.regions.boss
	var to *combatant
	best, replace := -1, -1
	for _, key := range p.Members {
		a := e.byID[key]
		if a == nil || !a.present() || origin != nil && distance(*origin, a.Actor.Position) > 1600 {
			continue
		}
		score, slot := b.jewelPriority(a, id)
		if score < 0 {
			continue
		}
		if to == nil || score > best || score == best && a.id < to.id {
			to, best, replace = a, score, slot
		}
	}
	if to == nil {
		return nil
	}
	if to.Bag == nil {
		to.Bag = &RaidBag{}
	}
	bag := to.Bag
	stats := b.items[id].Stats
	if replace >= 0 {
		old := bag.Equipped[replace]
		if !w.add(old, 1) {
			return nil
		}
		stats.MDef -= b.items[old].Stats.MDef
		stats.MaxMP -= b.items[old].Stats.MaxMP
		bag.Equipped[replace] = id
		e.events = append(e.events, CombatEvent{"raid_return", to.id, int64(old), 1})
	} else {
		bag.Equipped = append(bag.Equipped, id)
	}
	w.Stock[id]--
	bag.Received++
	bag.JewelDef += stats.MDef
	to.MaxMP = max(0, to.MaxMP+int64(stats.MaxMP))
	to.MP = min(to.MP, to.mpLimit())
	if bag.Target == id {
		bag.Target = 0
	}
	e.events = append(e.events, CombatEvent{"raid_equip", to.id, int64(id), int64(best)})
	return to
}
