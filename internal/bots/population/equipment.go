// Ordinary paperdoll upgrades adapted from L2Solo a09aef1 BotEquipmentUpgrade.
// Suitable is the server's wearable/class/armor compatibility verdict.
// Stopgap permits a legal non-pet weapon when the actor has no weapon.
package population

import "sort"

type Wearable struct {
	UpgradeItem
	Instance                          int64
	Worn, Suitable, Reserved, Stopgap bool
}
type EquipChange struct {
	Instance   int64
	Item, Slot int
}

func (w Wearable) scoreFor(caster bool) float64 {
	if w.Slot == 8 {
		return w.PDef
	}
	return w.score(caster)
}
func (w Wearable) change(slot int) EquipChange { return EquipChange{w.Instance, w.ID, slot} }

func torsoChanges(worn, best map[int]Wearable, caster bool) []EquipChange {
	full, chest, pants := best[15], best[10], best[11]
	split := chest.Instance != 0 && pants.Instance != 0
	current := worn[15].Instance != 0
	if current && full.Instance == 0 && !split {
		return nil
	}
	fs, ss := full.scoreFor(caster), chest.scoreFor(caster)+pants.scoreFor(caster)
	chooseFull := full.Instance != 0 && (fs > ss || current && (!split || fs == ss))
	slots := []int{10, 11}
	if chooseFull {
		slots = []int{15}
	}
	var out []EquipChange
	for _, slot := range slots {
		w := best[slot]
		if w.Instance != 0 && w.Instance != worn[slot].Instance {
			out = append(out, w.change(slot))
		}
	}
	return out
}

func (h Hunter) caster(explicit bool) bool {
	return explicit || h.Role == "mage" || h.Role == "healer" || h.Role == "buffer" && (h.ClassID == 0 || h.ClassID == 17 || h.ClassID == 49 || h.ClassID == 98)
}

// Upgrades uses actual instance IDs. A compatible paired item can move to
// the weaker side. Both weapon slots share one score.
func (h Hunter) Upgrades(items []Wearable, caster bool) []EquipChange {
	caster = h.caster(caster)
	worn, best := map[int]Wearable{}, map[int]Wearable{}
	scores := map[int]float64{}
	var choices []Wearable
	var spare Wearable
	seen := map[int64]bool{}
	for _, w := range items {
		if w.Instance <= 0 || w.ID <= 0 || seen[w.Instance] || w.priority() == 0 && w.Slot != 8 {
			continue
		}
		seen[w.Instance] = true
		if w.Worn {
			worn[w.slot()] = w
		}
		if w.Grade < 0 || w.Grade > grade(h.Level) || w.Base <= 0 || !w.Worn && w.Reserved {
			continue
		}
		if w.slot() == 7 && w.Stopgap && !w.Worn {
			a, b := w.scoreFor(caster), spare.scoreFor(caster)
			if spare.Instance == 0 || a > b || a == b && (w.Base < spare.Base || w.Base == spare.Base && w.ID < spare.ID) {
				spare = w
			}
		}
		if !w.Suitable {
			continue
		}
		if w.Worn {
			scores[w.slot()] = w.scoreFor(caster)
			best[w.Slot] = w
		} else {
			choices = append(choices, w)
		}
	}
	// Equal torso scores retain the current item, then the first bag entry.
	var ordinary []Wearable
	for _, w := range choices {
		if w.Slot == 10 || w.Slot == 11 || w.Slot == 15 {
			if b := best[w.Slot]; b.Instance == 0 || w.scoreFor(caster) > b.scoreFor(caster) {
				best[w.Slot] = w
			}
		} else {
			ordinary = append(ordinary, w)
		}
	}
	sort.SliceStable(ordinary, func(i, j int) bool {
		a, b := ordinary[i], ordinary[j]
		if a.scoreFor(caster) == b.scoreFor(caster) {
			return a.Base > b.Base
		}
		return a.scoreFor(caster) > b.scoreFor(caster)
	})
	weapon := worn[7].Slot
	var changes []EquipChange
	for _, w := range ordinary {
		slot := w.Slot
		switch slot {
		case 1, 2:
			slot = 1
			if scores[2] < scores[1] {
				slot = 2
			}
		case 4, 5:
			slot = 4
			if scores[5] < scores[4] {
				slot = 5
			}
		}
		key := slot
		if key == 14 {
			key = 7
		}
		if w.scoreFor(caster) <= scores[key] {
			continue
		}
		scores[key] = w.scoreFor(caster)
		if key == 7 {
			weapon = slot
		}
		changes = append(changes, w.change(slot))
	}
	if weapon == 0 && spare.Instance != 0 {
		weapon = spare.Slot
		changes = append(changes, spare.change(weapon))
	}
	out := torsoChanges(worn, best, caster)
	for _, c := range changes {
		if c.Slot != 8 || weapon != 14 {
			out = append(out, c)
		}
	}
	return out
}
