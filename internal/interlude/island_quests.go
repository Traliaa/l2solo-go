// Adapted from CT0 0.1.27 Q00109 and Q00110. See NOTICE.
package interlude

func (x *dwarfStep) searchNest() {
	switch x.n {
	case 31553:
		switch x.stage {
		case 0:
			if x.level < 66 || !x.has(7246) && !x.has(7247) {
				x.page = "31553-00a.htm"
			} else if x.action == "31553-01.htm" {
				x.stage = 1
			} else {
				x.page = "31553-00.htm"
			}
		case 1:
			x.page = "31553-01a.htm"
		case 2:
			if x.action == "31553-03.htm" {
				x.stage = 3
				x.clear(8083)
			} else {
				x.page = "31553-02.htm"
			}
		case 3:
			x.page = "31553-03.htm"
		}
	case 32015:
		if x.stage == 1 {
			if x.action == "32015-02.htm" {
				x.stage = 2
				x.swap(8083)
			} else {
				x.page = "32015-01.htm"
			}
		} else if x.stage == 2 {
			x.page = "32015-02.htm"
		}
	case 31554:
		if x.stage == 3 {
			if x.action == "31554-02.htm" {
				x.stage = -1
				x.delta[57] = 5168
			} else {
				x.page = "31554-01.htm"
			}
		}
	}
}

func (x *dwarfStep) primevalIsle() {
	switch x.n {
	case 31338:
		if x.stage == 0 {
			switch {
			case x.level < 75:
				x.page = "31338-00.htm"
			case x.action == "talk":
				x.page = "31338-01.htm"
			case x.action == "31338-02.htm":
				x.stage = 1
				x.swap(8777)
			}
		} else if x.stage == 1 {
			x.page = "31338-01c.htm"
		}
	case 32113:
		if x.stage == 1 {
			if x.action == "talk" {
				x.page = "32113-01.htm"
			}
			if x.action == "32113-03.htm" && x.has(8777) {
				x.stage = -1
				x.delta[57] = 169380
			}
		}
	}
}
