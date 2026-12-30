// Adapted from CT0 0.1.27 Q00103 and Q00104. See NOTICE.
package interlude

import "l2solo/internal/storage"

// In a group the Java script can advance a different character from
// the holder of the voucher or zombie head. takeItems tolerates absence.
func (x *dwarfStep) craftsman() {
	if x.stage == 0 && x.n == 30307 {
		switch {
		case x.race != 2:
			x.page = "30307-00.htm"
		case x.level < 11:
			x.page = "30307-02.htm"
		case x.action == "talk":
			x.page = "30307-03.htm"
		case x.action == "30307-05.htm":
			x.stage = 1
			x.swap(968)
		}
		return
	}
	if x.action != "talk" || x.stage < 1 || x.stage > 8 {
		return
	}
	switch x.n {
	case 30307:
		x.page = "30307-06.htm"
		if x.stage == 8 && x.has(974) {
			x.page = "30307-07.htm"
			x.swap(-974)
			x.villageReward()
		}
	case 30132:
		x.page = wolfFile(x.n, [...]int32{0, 1, 2, 2, 2, 3, 4, 5, 6}[x.stage])
		switch x.stage {
		case 1:
			if x.has(968) {
				x.swap(-968, 969)
				x.stage = 2
			}
		case 5:
			if x.has(971) {
				x.swap(-971, 972)
				x.stage = 6
			}
		case 7:
			if x.has(973) {
				x.swap(-973)
			}
			x.swap(974)
			x.stage = 8
		}
	case 30144:
		if x.stage >= 2 && x.stage <= 5 {
			x.page = wolfFile(x.n, x.stage-1)
		}
		switch x.stage {
		case 2:
			if x.has(969) {
				x.swap(-969, 970)
				x.stage = 3
			}
		case 4:
			if x.count(1107) >= 10 {
				if x.has(970) {
					x.swap(-970)
				}
				x.delta[1107] = -10
				x.swap(971)
				x.stage = 5
			}
		}
	}
}

func mirrorGuard(id int32) bool { return id == 30041 || id == 30043 || id == 30045 }

// Inventory is locked and sorted by object ID. Prefer spending a spare
// wand, then unequip the last one. Abandonment removes all three.
func (x *dwarfStep) mirrorEquipment(stock []storage.InterludeItem) int {
	for i, v := range stock {
		if v.EquippedSlot == 7 && v.ItemID == 748 && v.Quantity == 1 {
			x.wandEquipped = true
			if x.action == "abort" || x.items[748] == 0 {
				x.items[748]++
				return i
			}
			break
		}
	}
	return -1
}

func (x *dwarfStep) mirrors() {
	if x.stage == 0 && x.n == 30017 {
		switch {
		case x.race != 0:
			x.page = "30017-00.htm"
		case x.level < 10:
			x.page = "30017-01.htm"
		case x.action == "talk":
			x.page = "30017-02.htm"
		case x.action == "30017-03.htm":
			x.stage = 1
			x.delta[748] = 3
		}
		return
	}
	if x.stage < 1 || x.stage > 3 {
		return
	}
	if x.action == "kill" {
		if !x.wandEquipped || !x.has(748) || x.n < 27003 || x.n > 27005 {
			return
		}
		bound := 1135 + (x.n - 27003)
		if !x.has(bound) {
			x.swap(-748, bound)
			if x.has(1135, 1136, 1137) {
				x.stage = 3
			}
		}
		return
	}
	if x.action != "talk" {
		return
	}
	if mirrorGuard(x.n) {
		x.page = wolfFile(x.n, 1)
		if x.stage == 1 {
			x.stage = 2
		}
	} else if x.n == 30017 {
		x.page = "30017-04.htm"
		if x.stage == 3 && x.has(1135, 1136, 1137) {
			x.page = "30017-05.htm"
			x.clear(1135, 1136, 1137)
			x.villageReward()
		}
	}
}
