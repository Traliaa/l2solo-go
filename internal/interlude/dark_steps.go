// Adapted from CT0 Q00003, Q00008, Q00103 and Q00106. See NOTICE.
package interlude

func (x *dwarfStep) sealTalk() {
	if x.n != 30141 {
		return
	}
	switch x.stage {
	case 0:
		switch {
		case x.race != 2:
			x.page = "30141-00.htm"
		case x.level < 16:
			x.page = "30141-01.html"
		case x.action == "30141-03.htm":
			x.stage = 1
		case x.action == "talk":
			x.page = "30141-02.htm"
		}
	case 1:
		if x.action == "talk" {
			x.page = "30141-04.html"
		}
	case 2:
		if x.action == "talk" && x.has(1081, 1082, 1083) {
			x.page = "30141-06.html"
			x.stage = -1
			x.swap(956)
		}
	}
}

func (x *dwarfStep) adventureBegins() {
	switch x.n {
	case 30134:
		switch x.stage {
		case 0:
			if x.level < 3 || x.race != 2 {
				x.page = "30134-01.htm"
			} else if x.action == "30134-03.htm" {
				x.stage = 1
			} else {
				x.page = "30134-02.htm"
			}
		case 1, 2:
			x.page = "30134-04.htm"
		case 3:
			if x.action == "30134-06.htm" {
				x.stage = -1
				x.swap(7570, 7559)
			} else {
				x.page = "30134-05.htm"
			}
		}
	case 30355:
		switch x.stage {
		case 1:
			if x.action == "30355-02.htm" {
				x.stage = 2
				x.swap(7573)
			} else {
				x.page = "30355-01.htm"
			}
		case 2:
			x.page = "30355-03.htm"
		}
	case 30144:
		if x.stage == 2 {
			if x.action == "30144-02.htm" {
				x.stage = 3
				x.clear(7573)
			} else {
				x.page = "30144-01.htm"
			}
		} else if x.stage == 3 && x.action == "talk" {
			x.page = "30144-02.htm"
		}
	}
}
