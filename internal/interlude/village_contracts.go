// Adapted from CT0 Q00107 and Q00108. See NOTICE.
package interlude

func (x *dwarfStep) merciless() {
	if x.stage == 0 && x.n == 30568 {
		switch {
		case x.race != 3:
			x.page = "30568-00.htm"
		case x.level < 12:
			x.page = "30568-01.htm"
		case x.action == "talk":
			x.page = "30568-02.htm"
		case x.action == "30568-03.htm":
			x.stage = 1
			x.swap(1553)
		}
		return
	}
	if x.stage < 1 || x.stage > 7 {
		return
	}
	if x.n == 27041 && x.action == "kill" {
		if item := map[int32]int32{2: 1557, 4: 1556, 6: 1558}[x.stage]; item != 0 {
			x.swap(item)
			x.stage++
		}
		return
	}
	if x.n == 30580 && x.action == "talk" {
		x.page = "30580-01.htm"
		if x.stage == 1 {
			x.stage = 2
		}
		return
	}
	if x.n != 30568 {
		return
	}
	switch x.action {
	case "30568-06.htm":
		if x.stage == 3 || x.stage == 5 {
			x.stage = 0
		}
	case "30568-07.htm":
		if x.stage == 3 {
			x.stage = 4
			x.swap(-1553, 1554)
		}
	case "30568-09.htm":
		if x.stage == 5 {
			x.stage = 6
			x.swap(-1554, 1555)
		}
	case "talk":
		x.page = wolfFile(x.n, [...]int32{0, 4, 4, 5, 9, 8, 9, 10}[x.stage])
		if x.stage == 7 {
			x.villageReward()
		}
	}
}

func (x *dwarfStep) diamondFuss() {
	if x.stage == 0 && x.n == 30523 {
		switch {
		case x.race != 4:
			x.page = "30523-00.htm"
		case x.level < 10:
			x.page = "30523-01.htm"
		case x.action == "talk":
			x.page = "30523-02.htm"
		case x.action == "30523-03.htm":
			x.stage = 1
			x.swap(1559)
		}
		return
	}
	if x.stage < 1 || x.stage > 12 {
		return
	}
	if x.action == "kill" {
		x.diamondHunt()
		return
	}
	if x.action != "talk" {
		if x.n == 30555 && x.stage == 2 && x.action == "30555-02.htm" {
			x.swap(-1560, 1561)
			x.stage = 3
		}
		if x.n == 30526 && x.stage == 4 && x.action == "30526-02.htm" {
			x.swap(-1562, 1563)
			x.stage = 5
		}
		return
	}
	stage := x.stage
	var page int32
	switch x.n {
	case 30523:
		page = [...]int32{0, 4, 5, 5, 5, 5, 5, 6, 7, 7, 7, 7, 8}[stage]
		if stage == 7 {
			x.swap(-1566, 1567)
			x.stage = 8
		}
		if stage == 12 {
			x.villageReward()
		}
	case 30516:
		page = 2
		if stage == 1 {
			page = 1
			x.swap(-1559, 1560)
			x.stage = 2
		}
	case 30555:
		page = [...]int32{0, 0, 1, 3, 0, 0, 0, 4, 5, 5, 5, 5, 5}[stage]
	case 30529:
		if stage >= 3 {
			page = min(stage-2, 3)
		}
		if stage == 3 {
			x.swap(-1561, 1562)
			x.stage = 4
		}
	case 30526:
		page = [...]int32{0, 0, 0, 0, 1, 3, 4, 5, 6, 7, 8, 8, 8}[stage]
		if stage == 6 {
			x.clear(1564, 1565)
			x.swap(-1563, 1566)
			x.stage = 7
		}
		if stage == 8 {
			x.swap(-1567, 1568)
			x.stage = 9
		}
	case 30521:
		if stage >= 9 {
			page = min(stage-8, 3)
		}
		if stage == 9 {
			x.swap(-1568, 1569)
			x.stage = 10
		}
	case 30522:
		switch stage {
		case 10:
			page = 1
			x.swap(-1569, 1570)
			x.stage = 11
		case 11:
			page = 2 + 2*int32(x.roll(2))
		case 12:
			page = 3
		}
	}
	if page > 0 {
		x.page = wolfFile(x.n, page)
	}
}

// Both gems have independent rolls. Java giveItemRandomly stops rolling
// at the per-item cap and returns true only for a complete stack.
func (x *dwarfStep) diamondHunt() {
	if x.n == 20480 && x.stage == 11 && x.has(1570) && x.roll(100) < 20 {
		x.clear(1570)
		x.swap(1571)
		x.stage = 12
		return
	}
	if x.stage != 5 || !x.has(1563) {
		return
	}
	chance := map[int32]int{20323: 80, 20324: 60}[x.n]
	if chance == 0 {
		return
	}
	for _, item := range []int32{1564, 1565} {
		if x.count(item) < 10 && x.roll(100) < chance {
			x.swap(item)
		}
	}
	if x.count(1564) >= 10 && x.count(1565) >= 10 {
		x.stage = 6
	}
}
