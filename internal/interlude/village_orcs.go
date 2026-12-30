// Adapted from CT0 0.1.27 Q00105 and Q00106. See NOTICE.
package interlude

// Both handlers credit the killer only, even when grouped. The order item
// persists the random target across reconnects. IDs 27063 and 27066 are gaps.
var kabooChiefs = [...]int32{27059, 27060, 27061, 27062, 27064, 27065, 27067, 27068}

func (x *dwarfStep) skirmish() {
	if x.action == "kill" {
		if x.stage != 1 && x.stage != 3 {
			return
		}
		for i, chief := range kabooChiefs {
			if chief == x.n && int32(i/4)*2+1 == x.stage && x.has(1836+int32(i)) {
				x.swap(1844 + int32(i/4))
				x.stage++
				return
			}
		}
		return
	}
	if x.n != 30218 {
		return
	}
	if x.stage == 0 {
		switch {
		case x.race != 1:
			x.page = "30218-00.htm"
		case x.level < 10:
			x.page = "30218-01.htm"
		case x.action == "talk":
			x.page = "30218-02.htm"
		case x.action == "30218-03.htm":
			x.swap(1836 + int32(x.roll(4)))
			x.stage = 1
		}
		return
	}
	if x.action != "talk" || x.stage < 1 || x.stage > 4 {
		return
	}
	x.page = wolfFile(x.n, x.stage+4)
	switch x.stage {
	case 2:
		x.clear(1836, 1837, 1838, 1839, 1844)
		x.swap(1840 + int32(x.roll(4)))
		x.stage = 3
	case 4:
		x.villageReward()
	}
}

func (x *dwarfStep) forgottenTruth() {
	if x.action == "kill" {
		if x.n != 27070 || x.stage != 2 || x.roll(100) >= 20 || !x.has(985) {
			return
		}
		if !x.has(986) {
			x.swap(986)
		} else if !x.has(987) {
			x.swap(987)
			x.stage = 3
		}
		return
	}
	if x.stage == 0 && x.n == 30358 {
		switch {
		case x.race != 2:
			x.page = "30358-00.htm"
		case x.level < 10:
			x.page = "30358-02.htm"
		case x.action == "talk":
			x.page = "30358-03.htm"
		case x.action == "30358-05.htm":
			x.swap(984)
			x.stage = 1
		}
		return
	}
	if x.action != "talk" || x.stage < 1 || x.stage > 4 {
		return
	}
	switch x.n {
	case 30358:
		x.page = "30358-06.htm"
		if x.stage == 4 {
			x.page = "30358-07.htm"
			x.villageReward()
		}
	case 30133:
		x.page = wolfFile(x.n, x.stage)
		switch x.stage {
		case 1:
			x.clear(984)
			x.swap(985)
			x.stage = 2
		case 3:
			x.clear(985, 986, 987)
			x.swap(988)
			x.stage = 4
		}
	}
}
