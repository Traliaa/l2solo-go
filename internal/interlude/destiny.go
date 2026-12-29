// Adapted from CT0 Q00234, Q00235 and Q00373. See NOTICE.
package interlude

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type destinyChoice struct{ weapon, ingredient, catalyst int32 }

var destinyB = []int32{79, 97, 171, 175, 210, 234, 268, 287, 2626, 7883, 7889, 7893, 7901}
var destinyA = []int32{80, 288, 98, 150, 212, 235, 269, 2504, 5233, 7884, 7894, 7899}

func choiceNumber(a, prefix string) int32 {
	if !strings.HasPrefix(a, prefix) {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(a, prefix), ".htm"), 10, 32)
	return int32(n)
}
func (x *dwarfStep) show(s string) { x.page = fmt.Sprintf("%d-%s.htm", x.n, s) }
func (x *dwarfStep) destiny() {
	if x.action != "kill" && x.action != "talk" && x.action != "stab" {
		x.page = x.action
	}
	switch x.q {
	case 348:
		x.hanellin()
	case 234:
		x.whisper()
	case 235:
		x.mimir()
	case 373:
		x.reagents()
	default:
		x.soul()
	}
}
func (x *dwarfStep) whisper() {
	a, n, k := x.action, x.n, x.stage
	if a == "stab" && n == 29020 && k == 7 && !x.has(4673) {
		x.swap(4673)
		return
	}
	if k == 0 {
		if n != 31002 {
			return
		}
		if x.level < 75 {
			x.show("01")
		} else if a == "31002-03.htm" {
			x.stage = 1
		} else if a == "talk" {
			x.show("02")
		}
		return
	}
	if a != "talk" {
		switch {
		case n == 30182 && k == 3 && a == "30182-01c.htm" && !x.has(4672):
			x.swap(4672)
		case n == 30178 && k == 5 && a == "30178-01a.htm":
			x.stage = 6
		case n == 30833 && k == 6 && a == "30833-01b.htm":
			x.swap(4665)
			x.stage = 7
		case n == 31002 && k == 10 && strings.HasPrefix(a, "selectBGrade_"):
			id := choiceNumber(a, "selectBGrade_")
			if slices.Contains(destinyB, id) {
				x.choice.weapon = id
				x.show("13")
			}
		case n == 31002 && k == 10 && a == "confirmWeapon" && slices.Contains(destinyB, x.choice.weapon):
			x.stage = 10000 + x.choice.weapon
			x.show("14")
		case n == 31002 && k > 10000 && strings.HasPrefix(a, "selectAGrade_"):
			id := choiceNumber(a, "selectAGrade_")
			old := k - 10000
			if !slices.Contains(destinyB, old) || !slices.Contains(destinyA, id) {
				return
			}
			if !x.has(old) {
				x.show("15")
				return
			}
			x.swap(-old, id, 5011)
			x.choice.weapon = id
			x.stage = -1
			x.show("12")
		}
		return
	}
	switch n {
	case 31027, 31028, 31029, 31030:
		id := n - 26361
		x.show("02")
		if (k == 1 && id == 4666 || k == 2 && id > 4666) && !x.has(id) {
			x.swap(id)
			x.show("01")
		}
	case 30182:
		if k == 3 {
			x.show("01")
			if x.has(4672) {
				x.show("02")
			}
		}
	case 30847:
		if k == 4 && !x.has(4670) {
			x.swap(4670)
			x.show("01")
		} else if x.has(4670) {
			x.show("02")
		}
	case 30178:
		if k == 5 {
			x.show("01")
		} else if k > 5 {
			x.show("02")
		}
	case 30833:
		switch k {
		case 6:
			x.show("01")
		case 7:
			x.show("02")
			if x.has(4673) {
				x.swap(-4673, 4671)
				x.stage = 8
				x.show("03")
			}
		case 8, 9, 10:
			x.show("04")
		}
	case 31002:
		switch k {
		case 1:
			x.show("04b")
			if x.has(4666) {
				x.swap(-4666)
				x.stage++
				x.show("05")
			}
		case 2:
			x.show("05c")
			if x.has(4667, 4668, 4669) {
				x.swap(-4667, -4668, -4669)
				x.stage++
				x.show("06")
			}
		case 3:
			x.show("06b")
			if x.has(4672) {
				x.swap(-4672)
				x.stage++
				x.show("07")
			}
		case 4:
			x.show("07b")
			if x.has(4670) {
				x.swap(-4670)
				x.stage++
				x.show("08")
			}
		case 5, 6, 7:
			x.show("08b")
		case 8:
			if x.has(4671) {
				x.swap(-4671)
				x.stage++
				x.show("09")
			}
		case 9:
			x.show("09b")
			if x.count(1460) >= 984 {
				x.delta[1460] = -984
				x.stage++
				x.show("BGradeList")
			}
		case 10:
			x.show("BGradeList")
		default:
			if k > 10000 {
				x.choice.weapon = k - 10000
				x.show("15")
				if x.has(x.choice.weapon) {
					x.show("AGradeList")
				}
			}
		}
	}
}
func (x *dwarfStep) mimir() {
	a, k, n := x.action, x.stage, x.n
	if a == "kill" {
		if k == 3 && n == 20965 && x.roll(10) < 2 {
			x.swap(6322)
			x.stage++
		}
		if k == 6 && n == 21090 && x.roll(10) < 2 {
			x.swap(6318)
			x.stage++
		}
		return
	}
	if k == 0 {
		if n != 30721 {
			return
		}
		switch {
		case x.level < 75:
			x.show("01b")
		case !x.has(5011):
			x.show("01a")
		case a == "talk":
			x.show("01")
		case a == "30721-06.htm":
			x.stage = 1
		}
		return
	}
	if a != "talk" {
		switch a {
		case "30718-03.htm":
			if n == 30718 && k == 2 {
				x.stage++
			}
		case "30721-12.htm":
			if n == 30721 && k == 5 && x.has(6321) {
				x.stage++
				x.swap(5905)
			}
		case "30721-16.htm":
			if n == 30721 && k == 8 && x.has(6319, 5011, 5905) {
				x.clear(5011, 5905, 6319)
				x.swap(729)
				x.stage = -1
			}
		case "31149-02.htm", "31149-03.htm", "31149-05.htm", "31149-07.htm", "31149-success.htm":
			need := map[string]int{"31149-02.htm": 1, "31149-03.htm": 2, "31149-05.htm": 3, "31149-07.htm": 4, "31149-success.htm": 4}
			if n != 31149 || !x.has([]int32{5905, 6320, 6321, 6318}[:need[a]]...) {
				x.show("havent")
			} else if k == 7 && a == "31149-success.htm" {
				x.clear(6320, 6321, 6318)
				x.swap(6319)
				x.stage++
			}
		}
		return
	}
	switch n {
	case 30721:
		switch k {
		case 1:
			x.show("07")
			if x.has(6320) {
				x.stage++
				x.show("08")
			}
		case 2, 3, 4:
			x.show("10")
		case 5:
			x.show("11")
		case 6, 7:
			x.show("13")
		case 8:
			x.show("14")
		}
	case 30718:
		switch k {
		case 2:
			x.show("01")
		case 3:
			x.show("04")
		case 4:
			if x.has(6322) {
				x.clear(6322)
				x.swap(6321)
				x.stage++
				x.show("05")
			}
		default:
			if k > 4 {
				x.show("06")
			}
		}
	case 31149:
		x.show("01")
	}
}

type reagentRecipe struct{ amount, source, catalyst, product int32 }

var alchemy = []reagentRecipe{
	{10, 6011, 6017, 6021}, {10, 6012, 6018, 6022}, {10, 6013, 6018, 6023}, {10, 6014, 6017, 6024}, {10, 6015, 6017, 6025}, {10, 6016, 6018, 6026},
	{10, 6021, 6019, 6027}, {10, 6022, 6020, 6028}, {10, 6023, 6019, 6029}, {10, 6024, 6019, 6030}, {10, 6025, 6020, 6031}, {10, 6026, 6020, 6032},
	{1, 6028, 6031, 6033}, {1, 6029, 6030, 6034}, {1, 6029, 6019, 6320},
}
var reagentDrops = map[int32][4]int32{21066: {6010, 442000}, 21115: {6009, 470000}, 20828: {6008, 6019, 680, 1000}, 20822: {6007, 6018, 664, 844}, 21061: {6015, 6013, 729, 833}, 20813: {6014, 6019, 618, 1000}, 21111: {6011, 6012, 505, 750}}

func (x *dwarfStep) reagents() {
	a := x.action
	if a == "kill" {
		d, ok := reagentDrops[x.n]
		if !ok {
			return
		}
		if d[2] == 0 {
			if int32(x.roll(1000000)) < d[1] {
				x.swap(d[0])
			}
		} else if r := int32(x.roll(1000)); r < d[2] {
			x.swap(d[0])
		} else if r < d[3] {
			x.swap(d[1])
		}
		return
	}
	if x.n == 30166 {
		if x.stage == 0 {
			if x.level < 57 {
				x.show("01")
			} else if a == "talk" {
				x.show("02")
			} else if a == "30166-04.htm" {
				x.stage = 1
				x.swap(5904, 6317)
			}
		} else if a == "talk" {
			x.show("05")
		} else if a == "30166-09.htm" {
			x.stage = 0
		}
		return
	}
	if x.n != 31149 || x.stage != 1 {
		return
	}
	if a == "talk" {
		x.choice = destinyChoice{}
		x.show("01")
		return
	}
	if !x.has(5904) {
		x.show("04")
		return
	}
	switch {
	case strings.HasPrefix(a, "31149-03-"):
		id := choiceNumber(a, "31149-03-")
		for _, f := range alchemy {
			if f.source == id && x.count(id) >= f.amount {
				x.choice = destinyChoice{ingredient: id}
				return
			}
		}
		x.show("04")
	case strings.HasPrefix(a, "31149-06-"):
		id := choiceNumber(a, "31149-06-")
		if x.has(id) {
			x.choice.catalyst = id
		} else {
			x.show("04")
		}
	case strings.HasPrefix(a, "31149-12-"):
		temp := choiceNumber(a, "31149-12-")
		x.show("13")
		for _, f := range alchemy {
			if temp < 1 || temp > 3 || f.source != x.choice.ingredient || f.catalyst != x.choice.catalyst || x.count(f.source) < f.amount || !x.has(f.catalyst) {
				continue
			}
			x.delta[f.source] = -f.amount
			x.swap(-f.catalyst)
			x.choice = destinyChoice{}
			x.show("11")
			if x.roll(100) < []int{0, 100, 45, 15}[temp] {
				x.delta[f.product] = temp
				x.show(fmt.Sprint("12-", f.product))
			}
			return
		}
	}
}
func questPage(n int32, name string) string { return fmt.Sprintf("%d-%s.htm", n, name) }
