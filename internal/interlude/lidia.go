// Adapted from Living Worlds 0.1.27 Q00023 and Q00024. See NOTICE.
package interlude

// Page-only branches are constrained by the displayed bypass and pageSource.
func (x *dwarfStep) lidia() {
	if x.action == "talk" {
		x.page = ""
		switch x.n {
		case 31328:
			switch x.stage {
			case 0:
				switch {
				case !x.forest.prequel:
					x.page = "31328-00.htm"
				case x.level < 64:
					x.page = "31328-00a.htm"
				default:
					x.page = "31328-01.htm"
				}
			case 1:
				x.page = "31328-03.htm"
			case 2:
				x.page = "31328-07.htm"
			case 4:
				x.page = "31328-08.htm"
			case 5:
				x.page = "31328-10.htm"
			case 6, 7, 8, 9, 10:
				x.page = "31328-21.htm"
			}
		case 31526:
			switch {
			case x.stage == 2:
				x.stage, x.page = 3, "31526-00.htm"
			case x.stage == 3:
				switch {
				case x.has(7064):
					x.page = "31526-12.htm"
				case x.has(7148):
					x.page = "31526-06.htm"
				default:
					x.page = "31526-02.htm"
				}
			case x.stage > 3:
				x.page = "31526-13.htm"
			}
		case 31523:
			switch x.stage {
			case 6:
				x.page = "31523-01.htm"
				if x.forest.dukeBusy {
					x.page = "31523-03.htm"
				}
			case 7:
				x.page = "31523-04.htm"
			case 8, 9, 10:
				x.page = "31523-06.htm"
			}
		case 31524:
			if x.stage == 6 {
				x.page = "31524-01.htm"
			} else if x.stage > 6 {
				x.page = "31524-05.htm"
			}
		case 31386:
			switch x.stage {
			case 8:
				x.stage, x.page = 9, "31386-01.htm"
			case 9, 10:
				if x.stage == 10 && x.has(7150) {
					x.stage, x.page = -1, "31386-03.htm"
					x.delta[57] = 100000
				} else {
					x.stage, x.page = 9, "31386-02.htm"
				}
			}
		case 31530:
			switch x.stage {
			case 9:
				x.page = "31530-01.htm"
			case 10:
				x.page = "31530-03.htm"
			}
		}
		return
	}
	switch x.action {
	case "31328-02.htm":
		if x.stage == 0 && x.level >= 64 && x.forest.prequel {
			x.stage = 1
			x.swap(7063, 7149)
		}
	case "31328-06.htm":
		if x.stage == 1 {
			x.stage = 2
		}
	case "31526-05.htm", "31526-11.htm":
		if x.stage == 3 {
			item := int32(7148)
			if x.action == "31526-11.htm" {
				item = 7064
			}
			if !x.has(item) {
				x.swap(item)
			}
			if x.has(7148, 7064) {
				x.stage = 4
			}
		}
	case "31328-11.htm":
		if x.stage == 4 {
			x.stage = 5
		}
	case "31328-19.htm":
		if (x.stage == 4 || x.stage == 5) && x.has(7064, 7148) {
			x.stage = 6
		}
	case "31523-02.htm":
		if (x.stage == 6 || x.stage == 7) && !x.forest.dukeBusy {
			x.forest.summon = 31524
		}
	case "31524-04.htm":
		if x.stage == 6 && x.has(7064) {
			x.stage = 7
			x.swap(-7064)
		}
	case "31523-05.htm":
		x.forest.dig = x.stage == 7
	case "tomb_digger":
		x.page = ""
		if x.stage == 7 {
			x.stage, x.page = 8, "31523-06.htm"
			x.swap(7149)
		}
	case "31530-02.htm":
		if x.stage == 9 && x.has(7149) && !x.has(7150) {
			x.stage = 10
			x.swap(-7149, 7150)
		}
	}
}

func totemMob(id int32) bool {
	return id == 21557 || id == 21558 || id == 21560 || id >= 21563 && id <= 21567
}

// Java stores state separately from cond. Preserve the active dialogue even
// when the client condition has not changed, including the recovered hairpin.
func inhabitantsCond(stage int32) int32 {
	switch stage {
	case 203:
		return 2
	case 608, 609, 610:
		return 6
	case 708, 709, 710:
		return 7
	case 808, 809, 810:
		return 8
	case 1012:
		return 10
	case 1114:
		return 11
	}
	return stage
}

func (x *dwarfStep) inhabitants() {
	if x.action == "talk" {
		x.page = ""
		switch x.n {
		case 31389:
			switch x.stage {
			case 0:
				x.page = "31389-02.htm"
				if x.level >= 65 && x.forest.prequel {
					x.page = "31389-01.htm"
				}
			case 1:
				x.page = "31389-04.htm"
			case 2:
				x.page = "31389-05.htm"
			case 203:
				x.page = "31389-09.htm"
			case 3:
				if x.has(7153) {
					x.page = "31389-14.htm"
				}
			case 4:
				if x.has(7154) {
					x.page = "31389-15.htm"
				}
			case 5:
				x.page = "31389-20.htm"
			case 6, 8:
				x.page = "31389-22.htm"
			case 7:
				x.page = "31389-22.htm"
				if !x.has(7148) {
					x.stage, x.page = 8, "31389-21.htm"
					x.swap(7148)
				}
			}
		case 31531:
			if x.stage == 1 && x.has(7152) {
				x.page = "31531-01.htm"
			} else if x.stage == 2 {
				x.page = "31531-03.htm"
			}
		case 31532:
			switch x.stage {
			case 5:
				x.page = "31532-01.htm"
			case 6:
				if x.has(7065) {
					x.page = "31532-05.htm"
				}
			case 7, 8:
				x.page = "31532-07a.htm"
			case 608, 708, 808:
				x.page = "31532-08.htm"
			case 609, 709, 809:
				x.page = "31532-11.htm"
			case 610, 710, 810:
				x.page = "31532-15.htm"
			case 9, 10:
				x.page = "31532-20.htm"
			}
		case 31522:
			switch x.stage {
			case 10:
				if x.has(7151) {
					x.page = "31522-01.htm"
				}
			case 1012:
				x.page = "31522-04.htm"
			case 11:
				x.page = "31522-09.htm"
			case 1114:
				x.page = "31522-18.htm"
			}
		}
		return
	}
	switch x.action {
	case "31389-03.htm":
		if x.stage == 0 && x.forest.prequel && x.level >= 65 {
			x.stage = 1
			x.swap(7152)
		}
	case "31531-02.htm":
		if x.stage == 1 && x.has(7152) {
			x.stage = 2
			x.clear(7152)
		}
	case "31389-08.htm":
		if x.stage == 2 {
			x.stage = 203
		}
	case "31389-13.htm":
		if x.stage == 203 {
			x.stage = 3
			x.swap(7153)
		}
	case "see":
		if x.n == 25332 && x.stage == 3 && x.has(7153) {
			x.stage = 4
			x.clear(7153)
			x.swap(7154)
		}
	case "31389-19.htm":
		if x.stage == 4 && x.has(7154) {
			x.stage = 5
			x.clear(7154)
		}
	case "31532-04.htm":
		if x.stage == 5 {
			x.stage = 6
			x.swap(7065)
		}
	case "31532-06.htm":
		if (x.stage == 6 || x.stage == 7 || x.stage == 8) && x.has(7065) {
			if x.has(7148) {
				x.stage = x.stage*100 + 8
				x.clear(7065, 7148)
			} else {
				x.stage, x.page = 7, "31532-07.htm"
			}
		}
	case "31532-10.htm":
		if x.stage == 608 || x.stage == 708 || x.stage == 808 {
			x.stage++
		}
	case "31532-14.htm":
		if x.stage == 609 || x.stage == 709 || x.stage == 809 {
			x.stage++
		}
	case "31532-19.htm":
		if x.stage == 610 || x.stage == 710 || x.stage == 810 {
			x.stage = 9
		}
	case "kill":
		if x.stage == 9 && totemMob(x.n) && x.roll(100) < 10 {
			x.stage = 10
			x.swap(7151)
		}
	case "31522-03.htm":
		if x.stage == 10 && x.has(7151) {
			x.stage = 1012
			x.clear(7151)
		}
	case "31522-08.htm":
		if x.stage == 1012 {
			x.stage = 11
		}
	case "31522-17.htm":
		if x.stage == 11 {
			x.stage = 1114
		}
	case "31522-21.htm":
		if x.stage == 1114 && !x.has(7156) {
			x.stage = -1
			x.swap(7156)
		}
	}
}
