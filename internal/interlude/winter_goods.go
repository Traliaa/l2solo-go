// Adapted from CT0 0.1.27 Q00116_BeyondTheHillsOfWinter. See NOTICE.
package interlude

// Filaur consumes materials on talk, but issues the package on a later
// bypass. Persist payment under client condition 1 to survive a disconnect.
const winterPaid int32 = 101

func (x *dwarfStep) winterGoods() {
	switch x.n {
	case 30535:
		switch x.stage {
		case 0:
			switch {
			case x.level < 30 || x.race != 4:
				x.page = "30535-00.htm"
			case x.action == "talk":
				x.page = "30535-01.htm"
			case x.action == "30535-02.htm":
				x.stage = 1
			}
		case 1:
			if x.action != "talk" {
				return
			}
			if x.count(1833) < 20 || x.count(5589) < 5 || x.count(1661) < 10 {
				x.page = "30535-04.htm"
				return
			}
			x.delta[1833], x.delta[5589], x.delta[1661] = -20, -5, -10
			x.stage, x.page = winterPaid, "30535-03.htm"
		case winterPaid:
			if x.action == "30535-05.htm" {
				x.stage = 2
				x.swap(8098)
			} else {
				x.page = "30535-03.htm"
			}
		case 2:
			x.page = "30535-05.htm"
		}
	case 32052:
		if x.stage != 2 || !x.has(8098) {
			return
		}
		switch x.action {
		case "talk":
			x.page = "32052-00.htm"
		case "materials", "adena":
			x.page, x.stage = "32052-02.htm", -1
			if x.action == "materials" {
				x.delta[1463] = 1650
			} else {
				x.delta[57] = 16500
			}
		}
	}
}
