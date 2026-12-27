// Adapted from L2Solo a09aef1 WishNetwork.moneyQueue and the live solo
// branch of GearAcquisitionPlanner.preferredTarget.
package population

import (
	"math"
	"sort"
	"strings"
)

type Wish struct {
	Key                     string
	Price, Reserved         int64
	Worth                   *int64
	ValueHours              float64
	Priority                int
	Unsupported, Unresolved bool
}

func (w Wish) charge() int64 { return max(0, w.Price-max(0, w.Reserved)) }

type Funding struct {
	Wish
	Funded bool
	Ratio  float64
}
type Budget struct {
	Queue                         []Funding
	Gap                           string
	Available, Missing, Protected int64
	MoneyPrice                    float64
}

func moneyQueue(wishes []Wish, wallet, refill int64, floor float64) Budget {
	b := Budget{Available: max(0, max(0, wallet)-max(0, refill)), MoneyPrice: max(0, floor)}
	for _, w := range wishes {
		if w.Price <= 0 || !(w.ValueHours > 0) {
			continue
		}
		w.Priority = max(0, w.Priority)
		if w.Priority > 0 {
			worth := w.Price
			if w.Worth != nil {
				worth = min(worth, *w.Worth)
			}
			w.ValueHours = max(w.ValueHours, float64(worth)*floor)
		}
		b.Queue = append(b.Queue, Funding{Wish: w, Ratio: w.ValueHours / float64(w.Price)})
	}
	sort.SliceStable(b.Queue, func(i, j int) bool {
		a, c := b.Queue[i], b.Queue[j]
		if a.Priority != c.Priority {
			return a.Priority > c.Priority
		}
		if (a.charge() == 0) != (c.charge() == 0) {
			return a.charge() == 0
		}
		if a.Ratio != c.Ratio {
			return a.Ratio > c.Ratio
		}
		return a.Key < c.Key
	})
	var awaiting *Funding
	blocked := false
	for i := range b.Queue {
		w := &b.Queue[i]
		if w.Ratio < floor && !(w.Priority > 0 && w.ValueHours >= float64(w.Price)*floor) {
			continue
		}
		if w.Unsupported || w.Unresolved {
			if w.Priority > 0 && (awaiting == nil || strings.HasPrefix(awaiting.Key, "stock:") && !strings.HasPrefix(w.Key, "stock:")) {
				awaiting = w
			}
			continue
		}
		if blocked {
			continue
		}
		if w.charge() > b.Available {
			blocked = true
			b.Gap, b.Missing, b.MoneyPrice = w.Key, w.charge()-b.Available, max(floor, w.Ratio)
			continue
		}
		b.Available -= w.charge()
		w.Funded = true
	}
	b.Protected = max(0, wallet-b.Available)
	if blocked {
		b.Protected = max(0, wallet)
	} else if awaiting != nil {
		b.Gap = awaiting.Key
		b.Missing = max(0, awaiting.charge()-b.Available)
	}
	return b
}

// UpgradeItem rows are already compatible with the build. Effort is expected kills
// for a live route (4 for an affordable offer). Zero means no route.
type UpgradeItem struct {
	ID, Slot, Grade                    int
	Base                               int64
	PAtk, MAtk, PDef, MDef, MP, Effort float64
	Wish                               Wish
}

func (g UpgradeItem) slot() int {
	if g.Slot == 14 {
		return 7
	}
	return g.Slot
}
func (g UpgradeItem) priority() int {
	switch g.slot() {
	case 7:
		return 8
	case 6, 9, 10, 11, 12, 15:
		return 4
	case 1, 2, 3, 4, 5:
		return 1
	}
	return 0
}
func (g UpgradeItem) score(caster bool) float64 {
	switch g.priority() {
	case 8:
		if caster {
			return g.MAtk*3 + g.PAtk
		}
		return g.PAtk*2 + g.MAtk
	case 1:
		return g.MDef
	}
	return g.PDef + g.MP
}
func progressionCap(rank, level int) int64 {
	switch rank {
	case 1:
		if level < 24 {
			return 180000
		}
		if level < 30 {
			return 420000
		}
		return 800000
	case 2:
		if level < 44 {
			return 2290000
		}
		if level < 48 {
			return 2870000
		}
		return 4300000
	case 3:
		if level < 55 {
			return 9000000
		}
		return 15000000
	case 4:
		if level < 66 {
			return 30000000
		}
		return 60000000
	}
	return math.MaxInt64
}

type GearView struct {
	Owned, Candidates   []UpgradeItem
	Caster, MissingDual bool
	RequiredGrade       *int
}

func (h Hunter) upgrade(v GearView, bag Inventory) UpgradeItem {
	return h.selectUpgrade(v, bag, nil)
}

func (h Hunter) selectUpgrade(v GearView, bag Inventory, evaluate func(UpgradeItem) float64) UpgradeItem {
	v.Caster = v.Caster || h.Role == "mage" || h.Role == "healer" || h.Role == "buffer" && (h.ClassID == 0 || h.ClassID == 17 || h.ClassID == 49 || h.ClassID == 98)
	rank := grade(h.Level)
	if v.RequiredGrade != nil {
		rank = *v.RequiredGrade
	}
	weaponFirst := true
	best := map[int]float64{}
	owned := map[int]bool{}
	for _, g := range v.Owned {
		owned[g.ID] = true
		if g.slot() == 7 && g.Grade >= rank && !v.MissingDual {
			weaponFirst = false
		}
		best[g.slot()] = max(best[g.slot()], g.score(v.Caster))
	}
	var all, preferred, cheap []UpgradeItem
	for _, g := range v.Candidates {
		if g.ID <= 0 || g.Grade != rank || g.priority() == 0 || owned[g.ID] || bag[g.ID] > 0 {
			continue
		}
		covered := false
		for _, o := range v.Owned {
			if o.slot() == g.slot() && o.Grade == rank && (o.score(v.Caster) > g.score(v.Caster) || o.score(v.Caster) == g.score(v.Caster) && o.Base >= g.Base) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		all = append(all, g)
		if (g.slot() == 7) == weaponFirst {
			preferred = append(preferred, g)
		}
	}
	if len(preferred) > 0 {
		all = preferred
	}
	for _, g := range all {
		if g.Base <= progressionCap(rank, h.Level) {
			cheap = append(cheap, g)
		}
	}
	if len(cheap) > 0 || !weaponFirst || len(preferred) == 0 {
		all = cheap
	}
	sort.Slice(all, func(i, j int) bool { return cheaper(all[i], all[j]) })
	type opportunity struct {
		UpgradeItem
		value float64
	}
	var live []opportunity
	counts := map[int]int{}
	first := math.MaxInt
	for _, g := range all {
		batch := counts[g.slot()] / 3
		counts[g.slot()]++
		if batch > first {
			continue
		}
		if evaluate != nil {
			g.Effort = evaluate(g)
		}
		if !(g.Effort > 0) || math.IsInf(g.Effort, 0) {
			continue
		}
		if batch < first {
			first = batch
			live = nil
		}
		gain := max(1, g.score(v.Caster)-best[g.slot()]+2)
		live = append(live, opportunity{g, float64(g.priority()) * gain / max(1, g.Effort)})
	}
	if len(live) == 0 {
		return UpgradeItem{}
	}
	sort.Slice(live, func(i, j int) bool {
		a, b := live[i], live[j]
		if math.Abs(a.value-b.value) > 1e-6 {
			return a.value > b.value
		}
		if a.priority() != b.priority() {
			return a.priority() > b.priority()
		}
		return cheaper(a.UpgradeItem, b.UpgradeItem)
	})
	n := 1
	for n < len(live) && live[n].value >= live[0].value*.85 {
		n++
	}
	return live[int(uint32(h.ID)*2654435761)%n].UpgradeItem
}
func cheaper(a, b UpgradeItem) bool { return a.Base < b.Base || a.Base == b.Base && a.ID < b.ID }
