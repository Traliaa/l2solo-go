package interlude

import (
	"fmt"
	"strings"
	"time"
)

func (s *play) rememberDestiny(q, k int32) {
	switch q {
	case 234:
		s.whisperWeapon = max(0, k-10000)
	case 242:
		s.soulUsed = soulMask(k)
	}
}
func (s *play) destinyStep(m *courseMap, level int32) courseStep {
	target := int32(5)
	if s.activeSlot != 0 {
		if s.journal[247] != -1 {
			return s.soulStep(level)
		}
		target = 0
	} else {
		if level < 75 || s.journal[247] == -1 {
			return courseStep{}
		}
		if m.arena {
			target = 0
			for i := range subTargets {
				c := subTargets[(int(s.selected.ObjectID)+i)%len(subTargets)]
				if _, ok := s.game.classes[c]; !ok || !canAddClass(s.selected.ClassID, s.selected.Xp, s.game.experience.ToLevel[75], nil, c) {
					continue
				}
				for _, n := range m.masters {
					if teachesSub(n, c) {
						target = c
						break
					}
				}
				if target != 0 {
					break
				}
			}
			if target == 0 {
				return courseStep{}
			}
		} else {
			switch s.selected.ClassID {
			case 118, 57:
			case 5:
				target = 55
			default:
				return courseStep{}
			}
		}
		if _, ok := s.game.classes[target]; !ok {
			return courseStep{}
		}
		if s.journal[234] != -1 {
			return s.whisperStep(m)
		}
		if s.journal[235] != -1 {
			return s.mimirStep()
		}
	}
	cmd := fmt.Sprintf("ClassSlot add %d", target)
	if target == 0 {
		cmd = "ClassSlot switch 0"
	}
	var best *npc
	for _, n := range m.masters {
		if target != 0 && !teachesSub(n, target) {
			continue
		}
		if best == nil || distance3(position(s.selected), n.location()) < distance3(position(s.selected), best.location()) {
			best = n
		}
	}
	if best == nil {
		return courseStep{}
	}
	return dialog(best.data.ID, cmd)
}
func (s *play) temporaryGoal(id int32) bool {
	for _, n := range s.game.temporaryNPCs(time.Now()) {
		if n.data.ID == id && (n.dwarfOwner == 0 || n.dwarfOwner == s.selected.ObjectID) {
			return true
		}
	}
	return false
}
func (s *play) whisperStep(m *courseMap) courseStep {
	k := s.journal[234]
	talk := func(id int32, pages string) courseStep { return dwarfVisit(234, id, pages) }
	switch k {
	case 0:
		return talk(31002, "03")
	case 1, 2:
		for i, b := range []int32{25035, 25054, 25126, 25220} {
			chest := int32(31027 + i)
			if (i == 0) != (k == 1) || s.count(chest-26361) > 0 {
				continue
			}
			if s.temporaryGoal(chest) {
				return talk(chest, "")
			}
			return courseStep{trial: 234, mobs: []int32{b}}
		}
	case 3:
		if s.count(4672) == 0 {
			return talk(30182, "01c")
		}
	case 4:
		if s.count(4670) == 0 {
			return talk(30847, "")
		}
	case 5:
		return talk(30178, "01a")
	case 6:
		return talk(30833, "01b")
	case 7:
		if s.count(4673) > 0 {
			return talk(30833, "")
		}
		if distance3(position(s.selected), point{114077, 15882, 10078}) < 3000 {
			return courseStep{trial: 234, mobs: []int32{29020}, use: 4665}
		}
		if s.count(4295) > 0 {
			return dialog(31862, "BaiumEnter")
		}
		return s.hanellinStep(m)
	case 9, 10:
		if s.whisperWeapon != 0 {
			if s.count(s.whisperWeapon) == 0 {
				return s.gather(m, s.whisperWeapon)
			}
			return questActions(234, 31002, "selectAGrade_80")
		}
		if k == 9 && s.count(1460) < 984 {
			return s.gather(m, 1460)
		}
		for _, id := range destinyB {
			if s.count(id) > 0 {
				return questActions(234, 31002, fmt.Sprintf("selectBGrade_%d", id), "confirmWeapon")
			}
		}
		for _, id := range destinyB {
			if step := s.gather(m, id); len(step.mobs) > 0 {
				return step
			}
		}
		return courseStep{}
	}
	return talk(31002, "")
}
func (s *play) hanellinStep(m *courseMap) courseStep {
	talk := func(id int32, pages string) courseStep { return dwarfVisit(348, id, pages) }
	switch s.journal[348] {
	case 0:
		return talk(30864, "05")
	case 2:
		if s.count(4287) == 0 {
			return huntForCourse(20657, 20658)
		}
		return talk(30864, "09")
	case 4:
		return talk(30864, "17")
	case 21:
		return talk(30864, "")
	case 22:
		if s.count(4294) == 0 {
			if s.count(1831) < 5 {
				return s.gather(m, 1831)
			}
			if s.count(1061) == 0 {
				return s.gather(m, 1061)
			}
		}
		return talk(30864, "36")
	case 24:
		return huntForCourse(20829, 20828)
	}
	for _, r := range [][6]int32{{4289, 31001, 30978, 27182, 4292, 4397}, {4290, 30645, 30979, 27183, 4293, 4399}, {4288, 30144, 30980, 27184, 4291, 4398}} {
		if s.count(r[5]) != 0 {
			continue
		}
		if s.count(r[0]) > 0 {
			return talk(r[1], "")
		}
		if r[3] == 27184 && s.count(4291) > 0 {
			return talk(30977, "")
		}
		if s.journal[348] != 19 && s.count(r[4]) == 0 && s.temporaryGoal(r[3]) {
			return courseStep{trial: 348, mobs: []int32{r[3]}}
		}
		return talk(r[2], "")
	}
	return courseStep{}
}
func (s *play) mimirStep() courseStep {
	switch s.journal[235] {
	case 1:
		if s.count(6320) == 0 {
			return s.reagentStep(6320)
		}
	case 3:
		return huntForCourse(20965)
	case 6:
		return huntForCourse(21090)
	}
	return destinyDialog(235, s.journal[235], []int32{30721, 30721, 30718, 0, 30718, 30721, 0, 31149, 30721}, "06 - 03 - - 12 - success 16")
}
func (s *play) reagentStep(id int32) courseStep {
	if s.journal[373] != 1 {
		return dwarfVisit(373, 30166, "04")
	}
	for _, r := range alchemy {
		if r.product != id {
			continue
		}
		if s.count(r.source) < r.amount {
			return s.reagentStep(r.source)
		}
		if s.count(r.catalyst) < 1 {
			return s.reagentStep(r.catalyst)
		}
		return questActions(373, 31149, fmt.Sprintf("31149-03-%d.htm", r.source), fmt.Sprintf("31149-06-%d.htm", r.catalyst), "31149-12-1")
	}
	switch id {
	case 6012:
		return huntForCourse(21111)
	case 6013, 6015:
		return huntForCourse(21061)
	case 6018:
		return huntForCourse(20822)
	case 6019:
		return huntForCourse(20813, 20828)
	case 6017, 6020:
		for _, v := range []int32{6008, 6010} {
			if s.count(v) > 0 {
				return courseStep{use: v}
			}
		}
		return huntForCourse(20828, 21066)
	}
	return courseStep{}
}
func (s *play) soulStep(level int32) courseStep {
	for i, q := range []int32{241, 242, 246, 247} {
		k := s.journal[q]
		if k == -1 {
			continue
		}
		if level < []int32{50, 60, 65, 75}[i] || k == 0 && i != 0 && s.count(soulLetter(q)) == 0 {
			return courseStep{}
		}
		switch q {
		case 241:
			switch k {
			case 3:
				return huntForCourse(27113)
			case 6:
				return huntForCourse(20244, 20245)
			case 14:
				return huntForCourse(21508, 21509, 21510, 21511, 21512)
			case 20:
				if s.count(6029) < 5 {
					return s.reagentStep(6029)
				}
				if s.count(6033) == 0 {
					return s.reagentStep(6033)
				}
			}
			if k >= 0 && int(k) < len(talien) {
				r := talien[k]
				return dwarfVisit(q, r.npc, r.event)
			}
		case 242:
			switch k {
			case 4, 9:
				if k == 9 && s.count(7595) == 0 {
					return huntForCourse(27317)
				}
				step := dwarfVisit(q, 31752, "")
				if k == 9 {
					step = dwarfVisit(q, 31748, "03")
				}
				step.unused = 15 &^ s.soulUsed
				return step
			case 10:
				if s.temporaryGoal(31747) {
					return dwarfVisit(q, 31747, "")
				}
			}
			return destinyDialog(q, k, []int32{31742, 31743, 31744, 31751, 0, 31751, 30759, 30738, 30759, 0, 31746, 31743}, "- 05 02 02 - - 02 02 05 - - -")
		case 246:
			if k == 2 {
				if s.count(7591) == 0 {
					return huntForCourse(21541)
				}
				return huntForCourse(21544)
			}
			if k == 4 {
				return courseStep{trial: 246, mobs: []int32{25325}}
			}
			return destinyDialog(q, k, []int32{31740, 31741, 0, 31741, 0, 31741, 30721}, "04 02 - 05 - 08 02")
		case 247:
			return destinyDialog(q, k, []int32{31740, 31740, 31745}, "03 TELEPORT 05")
		}
	}
	return courseStep{}
}
func destinyDialog(q, k int32, ids []int32, pages string) courseStep {
	if k < 0 || int(k) >= len(ids) {
		return courseStep{}
	}
	return dwarfVisit(q, ids[k], strings.Trim(strings.Fields(pages)[k], "-"))
}
