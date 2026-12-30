// Adapted from CT0 Living Worlds 0.1.27 Q00033–Q00037. See NOTICE.
package interlude

import (
	"fmt"
	"l2solo/internal/storage"
)

type formalCost struct{ item, amount int32 }
type formalStep struct {
	npc, from, to       int32
	offer, event, short string
	costs               []formalCost
	give                int32
}

var formalSteps = map[int32][]formalStep{
	33: {
		{30838, 0, 1, "0", "1", "", nil, 0},
		{31520, 1, 2, "0", "1", "", nil, 0},
		{30838, 2, 3, "2", "3", "", nil, 0},
		{30838, 3, 4, "4", "5", "4a", []formalCost{{1882, 200}, {1868, 600}, {57, 200000}}, 0},
		{30164, 4, 5, "0", "1", "1a", []formalCost{{57, 300000}}, 0},
		{30838, 5, -1, "6", "7", "", nil, 7113},
	},
	34: {
		{30088, 0, 1, "0", "1", "", nil, 0},
		{30294, 1, 2, "0", "1", "", nil, 0},
		{30088, 2, 3, "2", "3", "", nil, 0},
		{30165, 3, 4, "0", "1", "", nil, 0},
		{30165, 5, 6, "2", "3", "", []formalCost{{7528, 10}}, 7161},
		{30088, 6, -1, "4", "5", "4a", []formalCost{{7161, 1}, {1866, 3000}, {1868, 5000}}, 7076},
	},
	35: {
		{30091, 0, 1, "0", "1", "", nil, 0},
		{30879, 1, 2, "0", "1", "", nil, 0},
		{30091, 3, 4, "2", "3", "", []formalCost{{7162, 10}}, 0},
		{30091, 4, -1, "4", "5", "4a", []formalCost{{1893, 5}, {1873, 500}, {4044, 150}}, 7077},
	},
	36: {
		{30847, 0, 1, "0", "1", "", nil, 0},
		{30847, 2, 3, "2", "3", "", []formalCost{{7163, 5}}, 0},
		{30847, 3, -1, "4", "5", "4a", []formalCost{{1893, 10}, {1891, 10}}, 7078},
	},
	37: {
		{30842, 0, 1, "0", "1", "", nil, 0},
		{31520, 1, 2, "0", "1", "", nil, 7164},
		{31521, 2, 3, "0", "1", "", []formalCost{{7164, 1}}, 7160},
		{31627, 3, 4, "0", "1", "", []formalCost{{7160, 1}}, 0},
		{31521, 4, 5, "2", "3", "", nil, 7159},
		{31520, 5, 6, "2", "3", "", []formalCost{{7159, 1}}, 0},
		{31520, 6, 7, "4", "5", "3a", []formalCost{{7076, 1}, {7077, 1}, {7078, 1}}, 0},
		{31520, 7, -1, "6", "7", "5a", []formalCost{{7113, 1}}, 6408},
	},
}

type formalDrop struct{ quest, stage, item, limit int32 }

var formalHunts = map[int32]formalDrop{
	20135: {35, 2, 7162, 10}, 20566: {36, 1, 7163, 5},
	20560: {34, 4, 7528, 10}, 20561: {34, 4, 7528, 10},
}

func formalPage(npc int32, step string) string {
	if step == "" {
		return ""
	}
	return fmt.Sprintf("%d-%s.htm", npc, step)
}

func (x *dwarfStep) formal() {
	x.page = ""
	stage := x.stage
	if x.q == 37 && stage == 5 && x.has(7076, 7077, 7078) {
		stage = 6
	}
	for _, step := range formalSteps[x.q] {
		if step.npc != x.n || step.from != stage {
			continue
		}
		page := func(i string) string { return formalPage(x.n, i) }
		if stage == 0 {
			parent := int32(6)
			if x.q == 33 {
				parent = 7
			}
			if x.level < 60 {
				x.page = page("0b")
				if x.q == 37 {
					x.page = page("0a")
				}
				return
			}
			if x.q != 37 && x.formalStage != parent {
				x.page = page("0a")
				return
			}
		}
		accepting := x.action == page(step.event)
		if x.action != "talk" && !accepting {
			return
		}
		for _, cost := range step.costs {
			if x.count(cost.item) < cost.amount && (accepting || x.n != 30164) {
				x.page = page(step.short)
				return
			}
		}
		x.page = page(step.offer)
		if !accepting {
			return
		}
		for _, cost := range step.costs {
			x.delta[cost.item] -= cost.amount
		}
		if step.give != 0 {
			x.swap(step.give)
		}
		x.stage, x.page = step.to, x.action
		return
	}
	if x.action == "talk" {
		x.page = formalPage(x.n, x.formalReminder())
	}
}

func (x *dwarfStep) formalReminder() string {
	switch x.n {
	case 30091:
		if x.stage == 1 || x.stage == 2 {
			return "1a"
		}
	case 30879:
		if x.stage > 1 {
			return "1a"
		}
	case 30847:
		if x.stage == 1 {
			return "1a"
		}
	case 30838:
		return map[int32]string{1: "1", 4: "5a"}[x.stage]
	case 30164:
		if x.stage == 5 {
			return "2"
		}
	case 31520:
		if x.q == 33 && x.stage > 1 || x.q == 37 && x.stage == 2 {
			return "1a"
		}

	case 30088:
		return map[int32]string{1: "1a", 3: "3a"}[x.stage]
	case 30294:
		if x.stage > 1 {
			return "1a"
		}
	case 30165:
		return map[int32]string{4: "1a", 6: "3a"}[x.stage]
	case 30842:
		if x.stage == 1 {
			return "2"
		}
	case 31521:
		if x.stage == 3 {
			return "1a"
		}
		if x.stage > 4 {
			return "3a"
		}
	case 31627:
		if x.stage > 3 {
			return "2"
		}
	}
	return ""
}

func (p *gamePack) loadFormal(root string, q dwarfQuest, pages map[string]string, extra map[int32]bool) error {
	items := map[int32]bool{}
	for _, step := range formalSteps[q.id] {
		extra[step.npc] = true
		event := formalPage(step.npc, step.event)
		if pages[event] == "" || !hasBypass(pages[formalPage(step.npc, step.offer)], "Script "+q.name+" "+event) {
			return fmt.Errorf("missing formal quest %d event %s", q.id, event)
		}
		if step.give != 0 {
			items[step.give] = true
		}
		for _, cost := range step.costs {
			items[cost.item] = true
		}
	}
	for npc, d := range formalHunts {
		if d.quest == q.id {
			extra[npc] = true
			items[d.item] = true
		}
	}
	for id := range items {
		if _, ok := p.defs[id]; ok {
			continue
		}
		item, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		p.defs[id] = item
	}
	return nil
}

// A consumed stack may free the slot needed by the reward.
func (x *dwarfStep) formalSlots(stock []storage.InterludeItem, defs itemDefs) int {
	slots := len(stock)
	for id, d := range x.delta {
		if x.q == 104 && id == 748 && d > 0 {
			slots += int(d)
			continue
		}
		if d > 0 && (!defs[id].stackable || x.items[id] == 0) {
			slots++
		}
		if d < 0 {
			left := -d
			for _, v := range stock {
				if v.ItemID != id || v.EquippedSlot != -1 {
					continue
				}
				if left < v.Quantity {
					break
				}
				slots--
				left -= v.Quantity
			}
		}
	}
	return slots
}
