// Adapted from CT0 0.1.27 Q00165–Q00170. See NOTICE.
package interlude

type darkOpening struct{ level, low, offer, item int32 }

var darkOpenings = map[int32]darkOpening{
	165: {3, 1, 2, 0}, 166: {2, 2, 3, 1088}, 167: {15, 2, 3, 1076},
	168: {3, 1, 2, 1153}, 169: {15, 2, 3, 0}, 170: {21, 2, 3, 0},
}
var bezoarChance = map[int32]int{20456: 3, 20529: 1, 20532: 1, 20536: 2}

func (x *dwarfStep) darkErrand() {
	if x.stage == 0 {
		if x.n != darkVillage[x.q].start {
			return
		}
		d := darkOpenings[x.q]
		switch {
		case x.q != 167 && x.race != 2:
			x.page = wolfFile(x.n, 0)
		case x.level < d.level:
			x.page = wolfFile(x.n, d.low)
		case x.action == "talk":
			x.page = wolfFile(x.n, d.offer)
		case x.action == wolfFile(x.n, d.offer+1):
			x.stage = 1
			if d.item != 0 {
				x.swap(d.item)
			}
		}
		return
	}
	if x.stage < 1 || x.stage > darkVillage[x.q].last {
		return
	}
	if x.action == "kill" {
		x.darkHunt()
		return
	}
	// A repeated acceptance is not a second start or a hand-in.
	if x.q == 165 && x.n == 30348 && x.action == "30348-03.htm" {
		x.page = "30348-04.htm"
		return
	}
	if x.q == 167 {
		x.kinship()
		return
	}
	if x.q == 169 && x.n == 30145 && x.stage == 2 && x.action == "30145-08.htm" && x.has(1031) {
		amount := 17000 + 20*int64(x.count(1030))
		if amount > 1<<31-1 {
			x.page = ""
			return
		}
		x.stage = -1
		x.swap(31)
		x.delta[57] = int32(amount)
		return
	}
	if x.action != "talk" {
		return
	}
	switch x.q {
	case 165:
		if x.n != 30348 {
			return
		}
		x.page = "30348-04.htm"
		if x.count(1160) >= 13 {
			x.page = "30348-05.htm"
			x.stage = -1
			x.delta[1060] = 5
			x.xp = 1000
		}
	case 166:
		if x.n == 30130 {
			x.page = "30130-05.htm"
			if x.stage == 2 {
				x.page = "30130-06.htm"
				x.stage = -1
				x.delta[57] = 500
				x.xp = 500
			}
			return
		}
		item := map[int32]int32{30135: 1089, 30139: 1090, 30143: 1091}[x.n]
		if item == 0 {
			return
		}
		if x.stage == 2 {
			x.page = wolfFile(x.n, 2)
		} else if !x.has(item) {
			x.page = wolfFile(x.n, 1)
			x.swap(item)
			if x.has(1089, 1090, 1091) {
				x.stage = 2
			}
		}
	case 168:
		x.deliverSupplies()
	case 169:
		if x.n != 30145 {
			return
		}
		x.page = "30145-05.htm"
		if x.stage == 2 {
			x.page = "30145-07.htm"
		} else if x.has(1030) {
			x.page = "30145-06.htm"
		}
	case 170:
		if x.n != 30305 {
			return
		}
		x.page = "30305-05.htm"
		if x.has(1046) {
			x.page = "30305-06.htm"
			x.stage = -1
			x.delta[57] = 102680
		}
	}
}

func (x *dwarfStep) darkHunt() {
	switch x.q {
	case 165:
		if chance := bezoarChance[x.n]; chance > 0 && x.stage == 1 && x.roll(3) < chance {
			x.swap(1160)
			if x.count(1160) >= 13 {
				x.stage = 2
			}
		}
	case 169:
		if x.n != 20105 && x.n != 20025 {
			return
		}
		// Java still rolls cracked skulls after the perfect skull.
		if x.roll(10) > 7 && !x.has(1031) {
			x.swap(1031)
			x.stage = 2
		} else if x.roll(10) > 4 {
			x.swap(1030)
		}
	case 170:
		if x.n == 27022 && x.stage == 1 {
			x.stage = 2
			x.swap(1046)
		}
	}
}

func (x *dwarfStep) kinship() {
	switch x.n {
	case 30350:
		if x.stage == 1 {
			x.page = "30350-05.htm"
		}
	case 30255:
		if x.stage == 2 {
			x.page = "30255-05.htm"
			return
		}
		switch x.action {
		case "talk":
			x.page = "30255-01.htm"
		case "30255-03.htm":
			x.stage = 2
			x.clear(1076)
			x.swap(1106)
			x.delta[57] = 2000
		case "30255-04.htm":
			x.stage = -1
			x.delta[57] = 3000
		}
	case 30210:
		if x.stage == 2 {
			if x.action == "30210-02.htm" {
				x.stage = -1
				x.delta[57] = 20000
			} else {
				x.page = "30210-01.htm"
			}
		}
	}
}

func (x *dwarfStep) deliverSupplies() {
	switch x.n {
	case 30349:
		x.page = wolfFile(x.n, [...]int32{0, 4, 5, 7, 6}[x.stage])
		switch x.stage {
		case 2:
			x.clear(1154)
			x.stage = 3
		case 4:
			x.stage = -1
			x.delta[57] = 820
		}
	case 30360:
		switch x.stage {
		case 1:
			x.page = "30360-01.htm"
			x.clear(1153)
			x.swap(1154, 1155, 1156)
			x.stage = 2
		case 2:
			x.page = "30360-02.htm"
		}
	case 30355, 30357:
		item := int32(1155)
		if x.n == 30357 {
			item = 1156
		}
		if x.stage == 3 && x.has(item) {
			x.page = wolfFile(x.n, 1)
			x.swap(-item, 1157)
			if x.count(1157) == 2 {
				x.stage = 4
			}
		} else if x.stage >= 3 {
			x.page = wolfFile(x.n, 2)
		}
	}
}
