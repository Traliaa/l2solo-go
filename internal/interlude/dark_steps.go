// Adapted from CT0 Q00003, Q00008, Q00103 and Q00106. See NOTICE.
package interlude

// In a group the Java script can advance a different character from
// the holder of the voucher or zombie head. takeItems tolerates absence.
func (x *dwarfStep) craftsman() {
	if x.stage == 0 && x.n == 30307 {
		switch {
		case x.race != 2:
			x.page = "30307-00.htm"
		case x.level < 11:
			x.page = "30307-02.htm"
		case x.action == "talk":
			x.page = "30307-03.htm"
		case x.action == "30307-05.htm":
			x.stage = 1
			x.swap(968)
		}
		return
	}
	if x.action != "talk" || x.stage < 1 || x.stage > 8 {
		return
	}
	switch x.n {
	case 30307:
		x.page = "30307-06.htm"
		if x.stage == 8 && x.has(974) {
			x.page = "30307-07.htm"
			x.swap(-974)
			x.villageReward()
		}
	case 30132:
		x.page = wolfFile(x.n, [...]int32{0, 1, 2, 2, 2, 3, 4, 5, 6}[x.stage])
		switch x.stage {
		case 1:
			if x.has(968) {
				x.swap(-968, 969)
				x.stage = 2
			}
		case 5:
			if x.has(971) {
				x.swap(-971, 972)
				x.stage = 6
			}
		case 7:
			if x.has(973) {
				x.swap(-973)
			}
			x.swap(974)
			x.stage = 8
		}
	case 30144:
		if x.stage >= 2 && x.stage <= 5 {
			x.page = wolfFile(x.n, x.stage-1)
		}
		switch x.stage {
		case 2:
			if x.has(969) {
				x.swap(-969, 970)
				x.stage = 3
			}
		case 4:
			if x.count(1107) >= 10 {
				if x.has(970) {
					x.swap(-970)
				}
				x.delta[1107] = -10
				x.swap(971)
				x.stage = 5
			}
		}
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
func noviceShotQuest(id int32) bool {
	switch id {
	case 101, 102, 103, 104, 105, 106, 107, 108, 257, 260, 265, 273, 293:
		return true
	}
	return false
}
func (x *dwarfStep) villageReward() {
	mage := x.class >= 10 && x.class <= 17 || x.class >= 25 && x.class <= 30 || x.class >= 38 && x.class <= 43 || x.class >= 49 && x.class <= 52 || x.class >= 94 && x.class <= 98 || x.class >= 103 && x.class <= 105 || x.class >= 110 && x.class <= 112 || x.class == 115 || x.class == 116
	if x.q == 103 {
		x.swap(975)
	} else {
		x.swap(989)
	}
	if mage {
		x.delta[2509] = 500
	} else {
		x.delta[1835] = 1000
	}
	if x.noviceAwards < 2 {
		if mage {
			x.delta[5790] = 3000
		} else {
			x.delta[5789] = 7000
		}
	}
	x.delta[1060] = 100
	for id := int32(4412); id <= 4416; id++ {
		x.delta[id] = 10
	}
	x.stage = -1
}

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
		if x.stage == 1 {
			if x.action == "30355-02.htm" {
				x.stage = 2
				x.swap(7573)
			} else {
				x.page = "30355-01.htm"
			}
		} else if x.stage == 2 {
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
