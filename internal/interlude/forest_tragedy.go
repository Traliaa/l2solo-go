// Adapted from CT0 Living Worlds 0.1.27 Q00022. See NOTICE.
package interlude

type forestStatus struct {
	dukeBusy, dig                              bool
	prequel, priestBusy, priestOwner, wellBusy bool
	summon                                     int32
}

func skullMob(id int32) bool { return id >= 21553 && id <= 21556 || id == 21561 }

// Persist the adventurer's memoState alongside condition 9 or 10. Only
// dwarfCond's decoded condition is sent to the client.
func (x *dwarfStep) tragedy() {
	x.page = ""
	switch x.n {
	case 31334:
		x.tifaren()
	case 31528:
		x.ghostPriest()
	case 31328:
		x.innocentin()
	case 31529:
		x.adventurer()
	case 31527:
		x.forestWell()
	case 27217:
		if x.has(7144) && (x.action == "hit" || x.action == "active") {
			if x.stage == 10 {
				x.stage = 1011
			} else if x.stage == 1011 && x.action == "active" {
				x.clear(7144)
				x.swap(7145)
				x.stage = 11
			}
		}
	default:
		if skullMob(x.n) && x.action == "kill" && x.stage == 4 && x.has(7141) && !x.has(7142) && x.roll(100) < 10 {
			x.swap(7142)
			x.stage = 5
		}
	}
}

func (x *dwarfStep) tifaren() {
	f := &x.forest
	switch x.action {
	case "talk":
		switch x.stage {
		case 0:
			x.page = "31334-01.htm"
		case 1, 3:
			x.page = "31334-05.htm"
		case 4, 5:
			if x.has(7141) {
				switch {
				case !x.has(7142):
					x.page = "31334-09.htm"
				case f.priestBusy:
					x.page = "31334-11.htm"
				default:
					x.page = "31334-10.htm"
				}
			}
		case 6, 7:
			if x.has(7141) {
				switch {
				case !f.priestBusy:
					x.page = "31334-17.htm"
				case f.priestOwner:
					x.page = "31334-15.htm"
				default:
					x.stage, x.page = 6, "31334-16.htm"
				}
			}
		case 8:
			if x.has(7141) {
				x.page = "31334-18.htm"
			}
		}
	case "31334-02.htm", "31334-04.htm":
		if x.stage == 0 {
			if x.level < 63 || !f.prequel {
				x.page = "31334-03.htm"
				return
			}
			x.page = x.action
			if x.action == "31334-04.htm" {
				x.stage = 1
			}
		}
	case "31334-07.htm":
		if x.stage == 1 || x.stage == 3 {
			if x.has(7141) {
				x.stage, x.page = 3, "31334-06.htm"
			} else {
				x.stage, x.page = 2, x.action
			}
		}
	case "31334-08.htm":
		if x.stage == 3 && x.has(7141) {
			x.stage, x.page = 4, x.action
		}
	case "31334-12.htm":
		if x.stage == 5 && x.has(7141, 7142) {
			x.page = x.action
		}
	case "31334-13.htm":
		if x.stage < 5 || x.stage > 7 || !x.has(7141) {
			return
		}
		if f.priestBusy {
			x.stage, x.page = 6, "31334-14.htm"
			return
		}
		if x.stage == 5 && !x.has(7142) {
			return
		}
		if x.stage <= 6 && x.has(7142) {
			x.clear(7142)
			x.stage = 7
		}
		x.page = x.action
		f.summon = 31528
	}
}

func (x *dwarfStep) ghostPriest() {
	if !x.forest.priestOwner {
		if x.action == "talk" {
			x.page = "31528-03.htm"
		}
		return
	}
	if x.stage != 6 && x.stage != 7 {
		return
	}
	switch x.action {
	case "talk":
		x.page = "31528-01.htm"
	case "31528-02.htm", "31528-04.htm", "31528-05.htm", "31528-06.htm", "31528-07.htm":
		x.page = x.action
	case "31528-08.htm":
		x.stage, x.page = 8, x.action
	}
}

func (x *dwarfStep) innocentin() {
	switch x.action {
	case "talk":
		switch x.stage {
		case 2:
			if !x.has(7141) {
				x.swap(7141)
				x.stage, x.page = 3, "31328-01.htm"
			}
		case 3:
			if x.has(7141) {
				x.page = "31328-01b.htm"
			}
		case 8:
			if x.has(7141) {
				x.page = "31328-02.htm"
			} else {
				x.page = "31328-04.htm"
			}
		case 9, 908, 909:
			x.page = "31328-09a.htm"
		case 14:
			if x.has(7147) {
				x.page = "31328-10.htm"
			}
		case 15:
			x.page = "31328-12.htm"
		case 16:
			x.stage, x.xp, x.sp = -1, 345966, 31578
			x.page = "31328-20.htm"
			if x.level < 63 {
				x.page = "31328-21.htm"
			}
		}
	case "31328-03.htm":
		if x.stage == 8 {
			x.clear(7141)
			x.page = x.action
		}
	case "31328-05.htm", "31328-06.htm", "31328-07.htm", "31328-08.htm":
		if x.stage == 8 && !x.has(7141) {
			x.page = x.action
		}
	case "31328-09.htm":
		if x.stage == 8 && !x.has(7141) {
			if !x.has(7143) {
				x.swap(7143)
			}
			x.stage, x.page = 9, x.action
		}
	case "31328-11.htm":
		if x.stage == 14 && x.has(7147) {
			x.clear(7147)
			x.stage, x.page = 15, x.action
		}
	case "31328-13.htm", "31328-14.htm", "31328-15.htm", "31328-16.htm", "31328-17.htm", "31328-18.htm":
		if x.stage == 15 {
			x.page = x.action
		}
	case "31328-19.htm":
		if x.stage == 15 {
			x.stage, x.page = 16, x.action
		}
	}
}

func (x *dwarfStep) adventurer() {
	switch x.action {
	case "talk":
		switch x.stage {
		case 9, 908, 909:
			if x.has(7143) {
				x.page = map[int32]string{9: "31529-01.htm", 908: "31529-03a.htm", 909: "31529-10.htm"}[x.stage]
			}
		case 10, 1011:
			if x.has(7144) {
				x.page = "31529-12.htm"
				if x.stage == 1011 {
					x.page = "31529-14.htm"
				}
			}
		case 11:
			if x.has(7145) && !x.has(7146) {
				x.stage, x.page = 12, "31529-15.htm"
			}
		case 13:
			if x.has(7145, 7146) {
				x.clear(7145, 7146)
				x.swap(7147)
				x.stage, x.page = 14, "31529-16.htm"
			}
		case 14:
			if x.has(7147) {
				x.page = "31529-17.htm"
			}
		}
	case "31529-02.htm":
		if x.stage == 9 {
			x.page = x.action
		}
	case "31529-03.htm":
		if x.stage == 9 && x.has(7143) {
			x.stage, x.page = 908, x.action
		}
	case "31529-04.htm", "31529-05.htm", "31529-06.htm", "31529-07.htm":
		if x.stage == 908 {
			x.page = x.action
		}
	case "31529-08.htm":
		if x.stage == 908 {
			x.stage, x.page = 909, x.action
		}
	case "31529-09.htm":
		if x.stage == 909 {
			x.page = x.action
		}
	case "31529-11.htm":
		if x.stage == 909 && !x.has(7144) {
			x.swap(7144)
			x.stage, x.page = 10, x.action
		}
	case "31529-13.htm", "31529-13a.htm":
		if x.stage == 10 {
			x.page = x.action
		}
	}
}

func (x *dwarfStep) forestWell() {
	switch x.action {
	case "talk":
		switch x.stage {
		case 10, 1011:
			if x.has(7144) {
				x.page = "31527-01.htm"
			}
		case 12:
			if x.has(7145) && !x.has(7146) {
				x.stage, x.page = 13, "31527-04.htm"
				x.swap(7146)
			}
		case 13, 14, 15, 16:
			x.page = "31527-05.htm"
		}
	case "31527-02.htm":
		if dwarfCond(22, x.stage) == 10 && x.has(7144) && !x.forest.wellBusy {
			x.forest.summon = 27217
			x.page = x.action
		} else {
			x.page = "31527-03.htm"
		}
	}
}
