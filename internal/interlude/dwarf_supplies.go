// CT0 Q00624 and the first alliance rank needed for Q00609 / Q00615.
// Solo reward path only. See NOTICE.
package interlude

import "fmt"

type supplyRoute struct {
	agent, shaman, chest, mark, opposing, badge, totem int32
}

func routeFor(q int32) supplyRoute {
	if q == 605 || q == 609 {
		return supplyRoute{31371, 31372, 31561, 7211, 7221, 7216, 7237}
	}
	return supplyRoute{31378, 31379, 31559, 7221, 7211, 7226, 7242}
}
func supplyMob(id int32) bool {
	switch id {
	case 21314, 21317, 21319, 21321, 21324, 21325, 21327, 21328, 21329, 21350, 21351, 21353, 21354, 21355:
		return true
	}
	return false
}
func (x *dwarfStep) ingredients() {
	switch x.action {
	case "talk":
		switch {
		case x.level < 73:
			x.page = "31521-03.htm"
		case x.stage == 0:
			x.page = "31521-01.htm"
		case x.stage == 1:
			x.page = "31521-06.htm"
		default:
			x.page = "31521-04.htm"
		}
	case "31521-02.htm":
		if x.stage == 0 && x.level >= 73 {
			x.stage = 1
		}
	case "kill":
		id := map[int32]int32{21319: 7202, 21314: 7203, 21321: 7204, 21317: 7204}[x.n]
		if x.stage == 1 && id != 0 && x.count(id) < 50 {
			x.swap(id)
			if x.count(7202) == 50 && x.count(7203) == 50 && x.count(7204) == 50 {
				x.stage = 2
			}
		}
	case "31521-05.htm":
		if x.stage != 2 {
			return
		}
		if x.count(7202) >= 50 && x.count(7203) >= 50 && x.count(7204) >= 50 {
			x.stage = 0
			x.swap(7080, 7205)
		} else {
			x.stage = 1
			x.page = "31521-07.htm"
		}
	}
}

func (x *dwarfStep) alliance() {
	r := routeFor(x.q)
	page := func(s string) string { return fmt.Sprint(x.n, "-", s) }
	switch x.action {
	case "talk":
		switch {
		case x.level < 74:
			x.page = page("02.htm")
		case x.stage == 0:
			x.page = page("01.htm")
		case x.stage == 2:
			x.page = page("13.html")
		case x.count(r.badge) >= 100:
			x.page = page("11.html")
		default:
			x.page = page("10.html")
		}
	case page("04.htm"):
		if x.stage != 0 || x.level < 74 {
			return
		}
		for i := range int32(5) {
			if x.has(r.opposing + i) {
				x.page = page("03.htm")
				return
			}
			if x.has(r.mark + i) {
				x.page = page("05.htm")
				return
			}
		}
		x.stage = 1
	case "kill":
		if x.stage != 1 || x.count(r.badge) >= 100 {
			return
		}
		offset := x.n - 21350
		if x.q == 611 {
			offset = x.n - 21324
		}
		if chance := map[int32]int{0: 500, 1: 500, 3: 509, 4: 521, 5: 519}[offset]; chance != 0 && x.roll(1000) < chance {
			x.swap(r.badge)
		}
	case page("26.html"):
		if x.stage > 0 {
			x.stage = 0
			x.clear(r.mark, r.mark+1, r.mark+2, r.mark+3, r.mark+4, r.badge+3, r.badge+4)
		}
	case page("12.html"):
		if x.stage == 1 && x.count(r.badge) == 100 && !x.has(r.mark) && !x.has(r.opposing) {
			x.stage = 2
			x.clear(r.badge)
			x.swap(r.mark)
		}
	}
}

func wisdomWatcher(id int32) int32 {
	switch id {
	case 21324, 21325, 21327, 21328, 21329, 21331, 21332, 21334, 21335, 21336, 21338, 21339, 21340, 21342, 21343, 21344, 21345, 21346, 21347, 21348, 21349:
		return 615
	case 21350, 21351, 21353, 21354, 21355, 21357, 21358, 21360, 21361, 21362, 21364, 21365, 21366, 21368, 21369, 21370, 21371, 21372, 21373, 21374, 21375:
		return 609
	}
	return 0
}

func (x *dwarfStep) wisdom() {
	r := routeFor(x.q)
	page := func(s string) string { return fmt.Sprint(x.n, "-", s) }
	eligible := false
	for i := range int32(5) {
		if x.has(r.mark + i) {
			eligible = true
		}
	}
	switch x.action {
	case "talk":
		switch x.n {
		case r.agent:
			switch {
			case x.level < 74:
				x.page = page("00b.html")
			case !eligible:
				x.page = page("00a.html")
			case x.stage == 0:
				x.page = page("01.htm")
			case x.stage == 1:
				x.page = page("03.html")
			}
		case r.shaman:
			switch x.stage {
			case 1:
				x.stage = 2
				x.page = page("01.html")
			case 2:
				x.page = page("02.html")
			case 102:
				x.stage = 2
				x.page = page("03.html")
			case 3:
				if x.has(r.totem) {
					x.stage = 0
					x.swap(r.totem+1, 7081)
					x.page = page("04.html")
				}
			}
		case r.chest:
			if x.stage == 2 || x.stage == 102 {
				x.page = page("01.html")
			}
		}
	case page("02.html"):
		if x.n == r.agent && eligible && x.stage == 0 && x.level >= 74 {
			x.stage = 1
		}
	case "watched":
		if x.stage == 2 {
			x.stage = 102
		}
	case "open_box":
		if x.n != r.chest || x.stage != 2 && x.stage != 102 {
			return
		}
		if !x.has(1661) {
			x.page = page("02.html")
			return
		}
		x.swap(-1661)
		if x.stage == 102 {
			x.page = page("04.html")
			return
		}
		x.stage = 3
		x.swap(r.totem)
		x.page = page("03.html")
	}
}
