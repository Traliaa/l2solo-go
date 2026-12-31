// Adapted from CT0 0.1.27 Q00118_ToLeadAndBeLed. See NOTICE.
package interlude

type oathContext struct {
	sponsor, near bool
	other         int32 // Q00123
}

func oathCondition(stage int32) int32 {
	if stage >= 106 && stage <= 308 && stage%100 >= 6 && stage%100 <= 8 {
		return stage % 100
	}
	if stage >= 6 {
		return 9
	} // invalid: missing saved armor choice
	return stage
}

func oathCrystals(stage int32) int32 {
	switch stage {
	case 3:
		return 922
	case 4, 5:
		return 771
	}
	return 0
}

func (x *dwarfStep) leadAndBeLed() {
	if x.action == "kill" {
		// CT0 passes 7 as a fractional probability, not 7 percent.
		switch x.n {
		case 20919, 20920, 20921:
			if (x.stage == 1 || x.stage == 2) && x.count(8062) < 10 {
				x.swap(8062)
				if x.count(8062) == 10 {
					x.stage = 2
				}
			}
		case 20927:
			if (oathCondition(x.stage) == 7 || oathCondition(x.stage) == 8) && x.oath.sponsor && x.oath.near && x.count(8063) < 8 {
				x.swap(8063)
				if x.count(8063) == 8 && oathCondition(x.stage) == 7 {
					x.stage++
				}
			}
		}
		return
	}
	if x.n != 30298 || x.stage < 0 {
		return
	}
	switch oathCondition(x.stage) {
	case 0:
		switch {
		case x.oath.other > 0:
			x.page = "30298-02b.html"
		case x.oath.other < 0:
			x.page = "30298-02a.htm"
		case x.level < 19 || !x.oath.sponsor:
			x.page = "30298-02.htm"
		case x.action == "30298-03.htm":
			x.stage = 1
		default:
			x.page = "30298-01.htm"
		}
	case 1, 2:
		if x.count(8062) < 10 {
			x.page = "30298-04.html"
			return
		}
		switch x.action {
		case "talk":
			x.page = "30298-05.html"
		case "30298-05d.html", "30298-05e.html", "30298-05f.html":
			x.stage = map[string]int32{"30298-05d.html": 3, "30298-05e.html": 4, "30298-05f.html": 5}[x.action]
			x.clear(8062)
		}
	case 3, 4, 5:
		if !x.oath.sponsor {
			x.page = [...]string{"30298-06a.html", "30298-06b.html", "30298-06c.html"}[x.stage-3]
		} else if x.oath.near {
			x.page = "30298-07.html"
		} else {
			x.page = [...]string{"30298-06.html", "30298-06d.html", "30298-06e.html"}[x.stage-3]
		}
	case 6:
		if x.action == "talk" {
			x.stage++
			x.page = "30298-15.html"
		}
	case 7, 8:
		if x.action != "talk" {
			return
		}
		if x.count(8063) < 8 {
			x.page = "30298-16.html"
			return
		}
		first := 7851 + (x.stage/100-1)*3
		x.swap(7850, first, first+1, first+2)
		x.stage, x.page = -1, "30298-17.html"
	}
}
