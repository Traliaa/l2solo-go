// Adapted from CT0 0.1.27 Q00416 and Q00417. See NOTICE.
package interlude

func (s fighterState) northern(q int32, e pathEvent, class, level int32) (fighterState, string) {
	parent, prof, id, script, wrong, low := int32(49), int32(50), int32(30585), shamanScript, "02", "03"
	if q == 417 {
		parent, prof, id, script, wrong, low = 53, 54, 30524, scavengerScript, "08", "02"
	}
	if s.stage == 0 {
		if e.npc != id {
			return s, ""
		}
		if e.cmd == "Script" {
			return s, "01"
		}
		if q == 417 && e.cmd == script+"30524-03.htm" {
			return s, "03"
		}
		if q == 416 && e.cmd != script+"30585-05.htm" && e.cmd != script+"30585-06.htm" || q == 417 && e.cmd != script+"30524-05.htm" {
			return s, ""
		}
		switch {
		case class == prof:
			return s, "02a"
		case class != parent:
			return s, wrong
		case level < 19:
			return s, low
		case s.items[len(elvenItems[q])-1] != 0:
			return s, "04"
		case s.items != (pathItems{}):
			return s, ""
		case q == 416 && e.cmd == script+"30585-05.htm":
			return s, "05"
		}
		s.stage = 1
		s.items[0] = 1
		if q == 416 {
			return s, "06"
		}
		return s, "05"
	}
	if class != parent {
		return s, ""
	}
	if q == 416 {
		return s.shaman(e)
	}
	return s.scavenger(e)
}

// Slots 0..15 correspond to 1616..1631. Only the first pair of leopards
// needs a separate counter. Later kills each advance the visible condition.
func (s fighterState) shamanKill(e pathEvent) fighterState {
	i := &s.items
	switch s.stage {
	case 1:
		if i[0] != 1 {
			return s
		}
		switch e.npc {
		case 20479:
			i[1] = 1
		case 20478:
			i[2] = 1
		case 20415:
			i[3] = 1
		default:
			return s
		}
		if i[1] == 1 && i[2] == 1 && i[3] == 1 {
			s.stage = 2
		}
	case 6:
		if e.npc == 20335 && i[8] == 1 && i[9] < 3 {
			i[9]++
			if i[9] == 3 {
				s.stage = 7
			}
		}
	case 9:
		if i[11] != 1 {
			return s
		}
		switch e.npc {
		case 20038, 20043:
			if e.roll < 0 || e.roll >= 10 {
				return s
			}
			if i[13] >= 8 || i[13] >= 6 && e.roll < 2 || i[13] == 5 && e.roll == 0 {
				i[13] = 0
			} else {
				i[13]++
			}
		case 27056:
			i[11], i[12], i[13] = 0, 1, 0
			s.stage = 10
		}
	case 14, 16, 18:
		if e.npc == 27319 {
			if s.stage == 14 && s.counter == 0 {
				s.counter = 1
			} else {
				s.counter = 0
				s.stage++
			}
		}
	}
	return s
}
func (s fighterState) shaman(e pathEvent) (fighterState, string) {
	if e.cmd == pathKill {
		return s.shamanKill(e), ""
	}
	i := &s.items
	talk := e.cmd == "Script"
	switch e.npc {
	case 30585:
		if s.stage == 4 && i[6] == 1 {
			switch e.cmd {
			case shamanScript + "30585-11a.htm":
				return s, "11a"
			case shamanScript + "30585-11b.htm":
				s.stage = 5
				i[6], i[7] = 0, 1
				return s, "11b"
			case shamanScript + "30585-11c.htm":
				s.stage = 12
				i[6] = 0
				return s, "11c"
			}
		}
		if talk {
			switch s.stage {
			case 1:
				return s, "07"
			case 2:
				if i[0] == 1 && i[1] == 1 && i[2] == 1 && i[3] == 1 {
					clear(i[:4])
					i[4], i[5] = 1, 1
					s.stage = 3
					return s, "08"
				}
			case 3:
				return s, "09"
			case 4:
				return s, "10"
			case 5:
				return s, "12"
			case 6, 7, 8, 9, 10, 11:
				return s, "13"
			case 12:
				return s, "11c"
			}
		}
	case 30592:
		if s.stage == 3 && i[4] == 1 && i[5] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case shamanScript + "30592-02.htm":
				return s, "02"
			case shamanScript + "30592-03.htm":
				i[4], i[5], i[6] = 0, 0, 1
				s.stage = 4
				return s, "03"
			}
		}
		if talk && s.stage == 4 {
			return s, "04"
		}
		if talk && s.stage > 4 && s.stage < 12 {
			return s, "05"
		}
	case 30502:
		if s.stage == 11 && e.cmd == shamanScript+"30502-07.htm" && i[14] == 1 {
			return fighterState{items: pathItems{15: 1}}, "07"
		}
		if talk {
			switch s.stage {
			case 5:
				if i[7] == 1 {
					i[7], i[8] = 0, 1
					s.stage = 6
					return s, "01"
				}
			case 6:
				return s, "02"
			case 7:
				if i[8] == 1 && i[9] == 3 {
					i[8], i[9], i[10] = 0, 0, 1
					s.stage = 8
					return s, "03"
				}
			case 8:
				return s, "04"
			case 9, 10:
				return s, "05"
			case 11:
				return s, "06"
			}
		}
	case 30593:
		if s.stage == 8 && i[10] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case shamanScript + "30593-02.htm":
				return s, "02"
			case shamanScript + "30593-03.htm":
				i[10], i[11] = 0, 1
				s.stage = 9
				return s, "03"
			}
		}
		if talk {
			switch s.stage {
			case 9:
				return s, "04"
			case 10:
				if i[12] == 1 {
					i[12], i[14] = 0, 1
					s.stage = 11
					return s, "05"
				}
			case 11:
				return s, "06"
			}
		}
	case 31979:
		if talk {
			switch {
			case s.stage == 12:
				s.stage = 13
				return s, "01"
			case s.stage >= 13 && s.stage < 21:
				return s, "02"
			case s.stage == 21:
				return fighterState{items: pathItems{15: 1}}, "03"
			}
		}
	case 32057:
		switch s.stage {
		case 13:
			if talk {
				return s, "01"
			}
			if e.cmd == shamanScript+"32057-02.htm" {
				s.stage = 14
				return s, "02"
			}
		case 14, 15, 16, 17, 18, 19:
			if talk {
				return s, "03"
			}
		case 20:
			if talk {
				return s, "04"
			}
			if e.cmd == shamanScript+"32057-05.htm" {
				s.stage = 21
				return s, "05"
			}
		}
	case 32090:
		if s.stage == 17 {
			switch e.cmd {
			case shamanScript + "32090-03.htm":
				return s, "03"
			case shamanScript + "32090-04.htm":
				s.stage = 18
				return s, "04"
			}
		}
		if talk {
			switch s.stage {
			case 14:
				return s, "01a"
			case 15:
				s.stage = 16
				return s, "01"
			case 16:
				return s, "01b"
			case 17:
				return s, "02"
			case 18:
				return s, "05"
			case 19:
				s.stage = 20
				return s, "06"
			}
		}
	}
	return s, ""
}

// Slots 0..14 are 1643..1657, followed by parcel 8543 and proof 1642.
// The counter tracks Mion points until her letter, then Hunter Bear kills.
func (s fighterState) scavengerKill(e pathEvent) fighterState {
	i := &s.items
	switch s.stage {
	case 5:
		if i[10] != 1 {
			return s
		}
		switch e.npc {
		case 20777:
			if e.roll < 0 || e.roll >= 100 {
				return s
			}
			// CT0 uses >= against a zero-based roll, including the boundary.
			if s.counter > 20 && int(s.counter-20)*10 >= e.roll {
				s.counter = 0
			} else {
				s.counter++
			}
		case 27058:
			if i[12] < 5 {
				i[12]++
				if i[12] == 5 {
					s.stage = 6
					s.counter = 0
				}
			}
		}
	case 7:
		if i[11] == 1 && e.roll >= 0 && i[13] < 20 && (e.npc == 20403 && e.roll < 33 || e.npc == 20508 && e.roll < 60) {
			i[13]++
			if i[13] == 20 {
				s.stage = 8
			}
		}
	}
	return s
}
func (s fighterState) mion(e pathEvent) (fighterState, string) {
	i := &s.items
	delivery := i[4]+i[5]+i[6] == 1
	paid := i[7]+i[8]+i[9] == 1
	letter := func() fighterState { return fighterState{stage: 4, items: pathItems{3: 1}} }
	if e.cmd == "Script" {
		switch {
		case i[0] == 1:
			return s, "01"
		case delivery:
			if s.counter < 10 {
				return s, "05"
			}
			return s, "08"
		case paid:
			if s.counter < 50 {
				return s, "12"
			}
			return letter(), "15"
		case s.stage == 4:
			return s, "13"
		case s.stage > 4:
			return s, "14"
		}
	}
	if (e.cmd == scavengerScript+"30519_1" && s.stage == 1 && i[0] == 1) || (e.cmd == scavengerScript+"30519_2" && s.stage == 3 && paid && s.counter < 50) {
		if e.roll < 0 || e.roll >= 3 {
			return s, ""
		}
		i[0] = 0
		clear(i[7:10])
		i[6-e.roll] = 1
		if s.stage == 1 {
			s.stage = 2
		}
		return s, [3]string{"02", "03", "04"}[e.roll]
	}
	if delivery {
		switch e.cmd {
		case scavengerScript + "30519-06.htm":
			return s, "06"
		case scavengerScript + "30519-07.htm":
			if s.counter < 10 {
				s.counter++
				return s, "07"
			}
		case scavengerScript + "30519-09.htm":
			if s.counter >= 30 {
				return letter(), "10"
			}
			s.counter++
			if s.counter <= 20 {
				return s, "07"
			}
			return s, "09"
		case scavengerScript + "30519-11.htm":
			if e.roll == 0 {
				return s, "06"
			}
			return s, "11"
		}
	}
	return s, ""
}
func (s fighterState) scavenger(e pathEvent) (fighterState, string) {
	if e.cmd == pathKill {
		return s.scavengerKill(e), ""
	}
	i := &s.items
	talk := e.cmd == "Script"
	switch e.npc {
	case 30524:
		if talk {
			if s.stage == 1 {
				return s, "06"
			}
			return s, "07"
		}
	case 30519:
		return s.mion(e)
	case 30525, 30517, 30538:
		if talk {
			slot := map[int32]int{30525: 4, 30517: 5, 30538: 6}[e.npc]
			if i[slot] == 1 && s.counter < 50 {
				page := "01"
				if s.counter >= 20 {
					page = "02"
				}
				s.counter += 10
				i[slot], i[slot+3] = 0, 1
				s.stage = 3
				return s, page
			}
			if i[slot+3] == 1 {
				return s, "03"
			}
		}
	case 30556:
		if s.stage == 8 && i[11] == 1 && i[13] == 20 {
			switch e.cmd {
			case scavengerScript + "30556-05b.htm":
				i[11], i[13], i[14] = 0, 0, 1
				s.stage = 9
				return s, "05b"
			case scavengerScript + "30556-06b.htm":
				i[11], i[13], i[15] = 0, 0, 1
				s.stage = 12
				return s, "06b"
			}
		}
		if talk {
			switch s.stage {
			case 4:
				if i[3] == 1 {
					i[3], i[10] = 0, 1
					s.stage = 5
					return s, "01"
				}
			case 5:
				return s, "02"
			case 6:
				if i[10] == 1 && i[12] == 5 {
					i[10], i[12], i[11] = 0, 0, 1
					s.stage = 7
					return s, "03"
				}
			case 7:
				return s, "04"
			case 8:
				return s, "05a"
			case 9:
				return s, "06a"
			case 10, 11:
				return s, "07"
			case 12:
				return s, "06c"
			}
		}
	case 30316:
		switch s.stage {
		case 9:
			if talk {
				return s, "01"
			}
			if i[14] == 1 && (e.cmd == scavengerScript+"30316-02.htm" || e.cmd == scavengerScript+"30316-03.htm") {
				i[14], i[1] = 0, 1
				s.stage = 10
				if e.cmd == scavengerScript+"30316-02.htm" {
					return s, "02"
				}
				return s, "03"
			}
		case 10:
			if talk {
				return s, "04"
			}
		case 11:
			if talk && i[2] == 1 {
				return fighterState{items: pathItems{16: 1}}, "05"
			}
		}
	case 30557:
		if s.stage == 10 && i[1] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case scavengerScript + "30557-02.htm":
				return s, "02"
			case scavengerScript + "30557-03.htm":
				i[1], i[2] = 0, 1
				s.stage = 11
				return s, "03"
			}
		}
	case 31958:
		if s.stage == 12 && i[15] == 1 {
			if talk {
				return s, "01"
			}
			if e.cmd == scavengerScript+"31958-02.htm" {
				return fighterState{items: pathItems{16: 1}}, "02"
			}
		}
	}
	return s, ""
}
