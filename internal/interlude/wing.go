// Adapted from CT0 0.1.27 Q00420_LittleWing. See NOTICE.
package interlude

import "slices"

// Internal substages retain the recovery and Mimyu flags across logins.
const (
	wingBroken         = 8
	wingRepair         = 9
	wingPaid           = 10
	wingBrokenAtMaria  = 11
	wingBrokenAtCronos = 12
)

func wingCondition(stage int32) int32 {
	switch stage {
	case wingBroken, wingPaid:
		return 4
	case wingRepair, wingBrokenAtMaria:
		return 2
	case wingBrokenAtCronos:
		return 3
	}
	return stage
}

type wingState struct {
	stage int32
	items [16]int32 // 3816..3831, excluding tradable dust and materials
}
type wingEvent struct {
	npc         int32
	action      string
	roll, bonus int
}
type wingResult struct {
	wingState
	page          string
	cost          map[int32]int32
	reward, extra int32
	sound         bool
	say           string
}

func wingCost(deluxe bool) map[int32]int32 {
	if deluxe {
		return map[int32]int32{1870: 10, 1871: 10, 1873: 5, 1875: 1, 2131: 1}
	}
	return map[int32]int32{1870: 10, 1871: 10, 1873: 3, 2130: 1}
}
func hasWingCost(stock map[int32]int32, deluxe bool) bool {
	for id, count := range wingCost(deluxe) {
		if stock[id] < count {
			return false
		}
	}
	return true
}

// Cumulative Wind and Star cutoffs, first without dust then with dust.
// The remaining probability awards Twilight.
var wingChances = [5][2][2]int{
	{{50, 85}, {45, 75}}, {{100, 100}, {90, 100}}, {{70, 100}, {60, 90}}, {{65, 95}, {55, 85}}, {{85, 100}, {70, 100}},
}

func (w wingState) broken() bool {
	return w.stage == wingBroken || w.stage == wingBrokenAtMaria || w.stage == wingBrokenAtCronos
}

func (w wingState) resolve(e wingEvent, level int32, stock map[int32]int32) wingResult {
	r := wingResult{wingState: w}
	if e.action == pathAbort && w.stage > 0 {
		return wingResult{}
	}
	if e.action == pathKill {
		r.kill(e)
		return r
	}
	if wingMenus[e.npc] == 0 {
		return r
	}
	talk := e.action == "Script"
	page := func(i int32) { r.page = wolfFile(e.npc, i) }
	link := func(i int32) bool { return e.action == wolfFile(e.npc, i) }
	stone := w.items[0]+w.items[1] == 1
	switch e.npc {
	case 30829:
		switch {
		case talk && w.stage != 0:
			page(4)
		case talk && level < 35:
			page(3)
		case talk:
			page(1)
		case level >= 35 && w == (wingState{}) && link(2):
			r.stage = 1
			page(2)
		}
	case 30610:
		switch {
		case w.stage == 1 && talk:
			page(1)
		case w.stage == 1 && (link(2) || link(3) || link(4)):
			r.page = e.action
		case w.stage == 1 && (link(5) || link(6)), w.broken() && (link(12) || link(13)):
			r.stage = 2
			if w.broken() {
				r.stage = wingRepair
			}
			if link(5) || link(12) {
				r.items[2] = 1
			} else {
				r.items[3] = 1
			}
			r.page = e.action
		case !talk:
			return r
		case w.broken():
			page(10)
		case w.stage == wingRepair && stone:
			page(14)
		case w.stage == 2 && stone:
			r.stage = 3
			page(8)
		case w.stage == 2 || w.stage == wingRepair:
			page(7)
		case w.stage == 3:
			page(9)
		case w.stage == 4 && stone:
			page(11)
		}
	case 30608:
		if stone && talk {
			page(6)
			return r
		}
		if w.stage != 2 && w.stage != wingRepair {
			return r
		}
		k := w.items[3]
		if k < 0 || k > 1 || w.items[2]+k != 1 {
			return r
		}
		if w.items[4] != 10+10*k || !hasWingCost(stock, k == 1) {
			page(1)
			return r
		}
		if talk {
			page(2 + 2*k)
		} else if link(3 + 2*k) {
			r.items[2+k], r.items[4], r.items[k] = 0, 0, 1
			r.cost = wingCost(k == 1)
			r.page = e.action
		}
	case 30711:
		switch {
		case talk && w.broken():
			page(9)
		case talk && w.stage == wingRepair:
			if stone {
				r.stage = 4
				page(5 + w.items[1])
			} else {
				page(10)
			}
		case w.stage == 3 && stone:
			switch {
			case talk:
				page(1)
			case link(2):
				page(2)
			case link(3):
				r.stage = 4
				page(3 + w.items[1])
			}
		case talk && w.stage == 4 && stone:
			page(7 + w.items[1])
		}
	case 30747:
		switch w.stage {
		case 4:
			if !stone {
				return r
			}
			if talk {
				page(1 + 2*w.items[1])
			} else if link(2 + 2*w.items[1]) {
				r.stage = wingPaid
				r.items[0], r.items[1] = 0, 0
				if w.items[1] == 1 {
					r.reward = 3499
				}
				r.page = e.action
			}
		case wingPaid:
			switch {
			case talk:
				page(6)
			case link(5):
				page(5)
			case link(7):
				r.stage = 5
				r.items[5] = 1
				page(7)
			}
		case 5:
			if talk {
				page(8)
			}
		case 6:
			if talk {
				page(9)
				for i := range eggMobs {
					if w.items[7+2*i] == 20 {
						page(10)
					}
				}
			}
		case 7:
			if talk {
				page(11)
				return r
			}
			dust := stock[3499] > 0
			if link(12) && dust {
				page(12)
				return r
			}
			validChoice := link(12) && !dust || (link(13) || link(14)) && dust
			if !validChoice || e.roll < 0 || e.roll >= 100 {
				return r
			}
			for i := range eggMobs {
				if w.items[7+2*i] != 1 {
					continue
				}
				var expected [16]int32
				expected[7+2*i] = 1
				if expected != w.items {
					return r
				}
				variant := 0
				if dust {
					variant = 1
				}
				cut := wingChances[i][variant]
				r.wingState = wingState{}
				r.reward = 3500
				if e.roll >= cut[0] {
					r.reward++
				}
				if e.roll >= cut[1] {
					r.reward++
				}
				switch {
				case link(12):
					page(15)
				case link(13):
					page(13)
				case link(14):
					r.cost = map[int32]int32{3499: 1}
					if e.bonus == 1 {
						r.extra = 3912
						page(14)
					} else {
						r.extra = 4038
						r.page = "30747-14t.htm"
					}
				}
				break
			}
		}
	default:
		i := e.npc - 30748
		if i < 0 || i >= 5 {
			return r
		}
		scale := 6 + 2*i
		shift := int32(0)
		if i == 3 {
			shift = 1
		}
		switch {
		case w.stage == 5 && w.items[5] == 1:
			switch {
			case talk:
				page(1)
			case i == 3 && link(2):
				page(2)
			case link(2 + shift):
				r.items[5], r.items[scale], r.stage = 0, 1, 6
				r.page = e.action
			}
		case w.stage == 6 && w.items[scale] == 1:
			switch {
			case w.items[scale+1] < 20 && talk:
				page(3 + shift)
			case w.items[scale+1] == 20 && i == 2 && talk:
				page(4)
			case w.items[scale+1] == 20 && (i == 2 && link(5) || i != 2 && talk):
				r.items[scale], r.items[scale+1], r.stage = 0, 1, 7
				if i == 2 {
					page(5)
				} else {
					page(4 + shift)
				}
			}
		case w.stage == 7 && talk:
			page(wingMenus[e.npc])
		}
	}
	return r
}

func (r *wingResult) kill(e wingEvent) {
	if e.roll < 0 {
		return
	}
	switch {
	case e.npc == 20231 && (r.stage == 2 || r.stage == wingRepair) && r.items[2]+r.items[3] == 1:
		limit := 10 + 10*r.items[3]
		if e.roll < 3 && r.items[4] < limit {
			r.items[4]++
			r.sound = r.items[4] < limit
		}
	case e.npc >= 20589 && e.npc <= 20599 && r.items[1] == 1 && e.roll < 30:
		switch wingCondition(r.stage) {
		case 2:
			r.stage = wingBrokenAtMaria
		case 3:
			r.stage = wingBrokenAtCronos
		default:
			r.stage = wingBroken
		}
		r.items[1] = 0
		r.say = "The stone... the Elven stone... broke..."
	case r.stage == 6:
		i := slices.Index(eggMobs[:], e.npc)
		if i < 0 || r.items[6+2*i] != 1 || r.items[7+2*i] >= 20 {
			return
		}
		if i == 4 || e.roll < 5 {
			r.items[7+2*i]++
			r.sound = r.items[7+2*i] < 20
		} else {
			r.say = [5]string{"If the eggs get taken, we're dead!", "", "Hey! Everybody watch the eggs!", "I thought I'd caught one share... Whew!", ""}[i]
		}
	}
}
