// Adapted from CT0 Possessor of a Precious Soul, parts 1–4. See NOTICE.
package interlude

import "math/bits"

type soulLink struct {
	npc         int32
	page, event string
	take, give  int32
}

// Index is the current client condition. Empty event denotes an objective.
var talien = []soulLink{
	{31739, "01", "03", 0, 0}, {30753, "01", "02", 0, 0}, {30754, "01", "02", 0, 0}, {},
	{31739, "06", "07", 7587, 0}, {31042, "01", "02", 0, 0}, {}, {31042, "04", "05", 7597, 7589},
	{31739, "09", "10", 7589, 0}, {30692, "01", "02", 0, 7588}, {31739, "12", "13", 7588, 0},
	{31742, "01", "02", 0, 0}, {31744, "01", "02", 0, 0}, {31336, "01", "02", 0, 0}, {},
	{31336, "04", "05", 7598, 7599}, {31743, "01", "02", 7599, 0}, {31742, "04", "05", 0, 0},
	{31740, "01", "02", 0, 0}, {31272, "01", "02", 0, 0}, {31272, "04", "05", 6033, 0}, {31740, "04", "05", 0, 7677},
}

func soulLetter(q int32) int32 {
	switch q {
	case 242:
		return 7677
	case 246:
		return 7678
	case 247:
		return 7679
	}
	return 0
}
func (x *dwarfStep) soul() {
	k, n, a := x.stage, x.n, x.action
	if k == 0 {
		threshold := map[int32]int32{241: 50, 242: 60, 246: 65, 247: 75}[x.q]
		letter := soulLetter(x.q)
		if letter != 0 && !x.has(letter) {
			x.page = ""
			return
		}
		if !x.sub || x.level < threshold {
			x.show("02")
			return
		}
		if x.q == 242 && n == 31742 && a == "talk" {
			x.swap(-7677)
			x.stage = 1
			x.show("03")
			return
		}
	}
	if !x.sub {
		x.page = ""
		return
	}
	if a == "kill" {
		x.soulKill()
		return
	}
	switch x.q {
	case 241:
		if k < 0 || int(k) >= len(talien) {
			return
		}
		link := talien[k]
		if n != link.npc {
			if a == "talk" {
				x.page = soulHints[[2]int32{k, n}]
			}
			return
		}
		if a == "talk" {
			x.show(link.page)
			if k == 20 && (!x.has(6033) || x.count(6029) < 5) {
				x.show("03")
			}
			return
		}
		if a != questPage(n, link.event) {
			return
		}
		if k == 20 {
			if !x.has(6033) || x.count(6029) < 5 {
				x.show("07")
				return
			}
			x.delta[6029] = -5
		}
		if link.take != 0 {
			x.delta[link.take] = -1
		}
		if k == 7 {
			x.delta[7597] = -10
		}
		if k == 15 {
			x.delta[7598] = -5
		}
		if link.give != 0 {
			x.swap(link.give)
		}
		x.stage++
		if k == 21 {
			x.stage = -1
			x.xp = 263043
		}
	case 242:
		x.unicorn()
	case 246:
		if a == "talk" {
			x.page = soulThird[[2]int32{k, n}]
			return
		}
		switch {
		case k == 0 && n == 31740 && a == "31740-04.htm":
			x.swap(-7678)
			x.stage = 1
		case k == 1 && n == 31741 && a == "31741-02.htm":
			x.stage = 2
		case k == 3 && n == 31741 && a == "31741-05.htm":
			x.swap(-7591, -7592)
			x.stage = 4
		case k == 5 && n == 31741 && a == "31741-08.htm":
			x.swap(-7593, 7594)
			x.stage = 6
		case k == 6 && n == 30721 && a == "30721-02.htm":
			x.swap(-7594)
			x.finish(7679, 719843, 0)
		}
	case 247:
		if n == 31740 {
			switch {
			case a == "talk":
				x.show([]string{"01", "04", "06"}[k])
			case k == 0 && a == "31740-03.htm":
				x.swap(-7679)
				x.stage = 1
			case k >= 1 && a == "TELEPORT":
				x.stage = 2
				x.teleport = true
			}
		} else if n == 31745 && k == 2 {
			if x.level < 75 {
				x.show("06")
			} else if a == "talk" {
				x.show("01")
			} else if a == "31745-05.htm" {
				x.finish(7694, 93836, 0)
			}
		}
	}
}

var soulHints = map[[2]int32]string{
	{1, 31739}: "31739-04.htm", {2, 31739}: "31739-05.htm", {3, 31739}: "31739-05.htm", {5, 31739}: "31739-08.htm", {9, 31739}: "31739-11.htm", {11, 31739}: "31739-14.htm",
	{2, 30753}: "30753-03.htm", {3, 30754}: "30754-03.htm", {6, 31042}: "31042-03.htm", {8, 31042}: "31042-06.htm", {10, 30692}: "30692-03.htm",
	{12, 31742}: "31742-03.htm", {18, 31742}: "31742-06.htm", {13, 31744}: "31744-03.htm", {14, 31336}: "31336-03.htm", {16, 31336}: "31336-06.htm",
	{17, 31743}: "31743-03.htm", {19, 31740}: "31740-03.htm", {21, 31272}: "31272-06.htm",
}
var soulThird = map[[2]int32]string{{0, 31740}: "31740-01.htm", {1, 31740}: "31740-05.htm", {1, 31741}: "31741-01.htm", {2, 31741}: "31741-03.htm", {3, 31741}: "31741-04.htm", {4, 31741}: "31741-06.htm", {5, 31741}: "31741-07.htm", {6, 31741}: "31741-09.htm", {6, 30721}: "30721-01.htm"}

func (x *dwarfStep) soulKill() {
	n := x.n
	switch x.q {
	case 241:
		switch {
		case x.stage == 3 && n == 27113:
			x.swap(7587)
			x.stage++
		case x.stage == 6 && (n == 20244 || n == 20245) && x.roll(100) <= 60 && x.count(7597) < 10:
			x.swap(7597)
			if x.count(7597) == 10 {
				x.stage++
			}
		case x.stage == 14 && n >= 21508 && n <= 21512 && x.roll(100) <= 30 && x.count(7598) < 5:
			x.swap(7598)
			if x.count(7598) == 5 {
				x.stage++
			}
		}
	case 242:
		if n == 27317 && dwarfCond(242, x.stage) == 9 && x.count(7595)+int32(bits.OnesCount32(uint32(soulMask(x.stage)))) < 4 {
			x.swap(7595)
		}
	case 246:
		if x.stage == 4 && n == 25325 && !x.has(7593) {
			x.swap(7593)
			x.stage = 5
		}
		if x.stage == 2 && (n == 21541 || n == 21544) && x.roll(10) < 2 {
			id := int32(7591)
			if n == 21544 {
				id++
			}
			if !x.has(id) {
				x.swap(id)
			}
			if x.has(7591, 7592) {
				x.stage = 3
			}
		}
	}
}

// Four individual world objects must be used. Save the mask across login.
func soulMask(stage int32) int32 {
	if stage >= 100 {
		return stage % 100
	}
	return 0
}

var soulSecond = map[[2]int32]string{
	{1, 31742}: "31742-04.htm", {2, 31742}: "31742-05.htm", {1, 31743}: "31743-01.htm", {2, 31743}: "31743-06.htm", {2, 31744}: "31744-01.htm", {3, 31744}: "31744-03.htm",
	{3, 31751}: "31751-01.htm", {4, 31751}: "31751-03.htm", {6, 31751}: "31751-05.htm", {6, 30759}: "30759-01.htm", {7, 30759}: "30759-03.htm", {8, 30759}: "30759-04.htm", {9, 30759}: "30759-06.htm",
	{7, 30738}: "30738-01.htm", {8, 30738}: "30738-03.htm", {9, 31746}: "31746-01.htm", {11, 31747}: "31747-02.htm",
}

func (x *dwarfStep) unicorn() {
	n, k, a := x.n, dwarfCond(242, x.stage), x.action
	if a == "talk" {
		x.page = soulSecond[[2]int32{k, n}]
	}
	switch {
	case n == 31743 && k == 1 && a == "31743-05.htm":
		x.stage = 2
	case n == 31744 && k == 2 && a == "31744-02.htm":
		x.stage = 3
	case n == 31751 && k == 3 && a == "31751-02.htm":
		x.stage = 4
	case n == 31752 && k == 4 && a == "talk", n == 31748 && k == 9 && a == "31748-03.htm":
		mask := soulMask(x.stage)
		if x.bit == 0 || mask&x.bit != 0 {
			x.page = ""
			return
		}
		mask |= x.bit
		if k == 9 {
			x.swap(-7595)
		} else {
			x.show("01")
		}
		x.stage = k*100 + mask
		if mask == 15 {
			x.stage = k + 1
			if k == 4 {
				x.swap(7590)
				x.show("02")
			}
		}
	case n == 31751 && k == 5 && a == "talk" && x.has(7590):
		x.show("04")
		x.stage = 6
	case n == 30759 && k == 6 && a == "30759-02.htm":
		x.stage = 7
	case n == 30738 && k == 7 && a == "30738-02.htm":
		x.swap(7596)
		x.stage = 8
	case n == 30759 && k == 8 && a == "30759-05.htm":
		x.swap(-7590, -7596)
		x.stage = 9
	case n == 31748 && k == 9 && a == "talk":
		x.show("01")
		if x.has(7595) {
			x.show("02")
		}
	case n == 31746 && k == 10 && a == "talk":
		x.show("02")
		x.spawn = 31747
	case n == 31747 && k == 10 && a == "talk":
		x.show("01")
		x.stage = 11
	case n == 31743 && k == 11 && a == "talk":
		x.show("07")
		x.finish(7678, 455764, 0)
	}
}
