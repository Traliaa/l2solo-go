package interlude

import (
	"fmt"
	"time"

	pr "l2solo/internal/interlude/profession"
)

func (s *play) sagaStep(m *courseMap) courseStep {
	class := s.selected.ClassID
	if class == 57 && s.game.dwarves != nil && s.game.report.Warsmith {
		d := dwarfSagas[100]
		q := pr.Saga{From: 57, To: 118, ID: 100}
		for i, v := range d.masters {
			q.NPC[i] = int(v)
		}
		for i, v := range d.mobs {
			q.Mob[i] = int(v)
		}
		return s.sagaObjective(m, q)
	}
	if s.career != nil && s.game.careers != nil {
		for _, q := range s.game.careers.sagas {
			if q.From == int(class) {
				return s.sagaObjective(m, q)
			}
		}
	}
	return courseStep{}
}

func questActions(q, n int32, actions ...string) courseStep {
	step := dwarfVisit(q, n, "")
	for _, action := range actions {
		if step.choice != "" {
			step.commands = append(step.commands, step.choice[:len(step.choice)-4]+action)
		}
	}
	return step
}

func (s *play) sagaObjective(m *courseMap, q pr.Saga) courseStep {
	id := q.ID
	if s.game.classes[int32(q.To)].class != int32(q.To) {
		return courseStep{}
	}
	talk := func(i int, a ...string) courseStep {
		n := int32(q.NPC[i])
		if id == 100 {
			return questActions(100, n, a...)
		}
		step := scriptDialog(n, s.game.careers.scripts[id], a)
		step.trial = id
		return step
	}
	fight := func(i int) courseStep { return courseStep{trial: id, mobs: []int32{int32(q.Mob[i])}} }
	live := func(i int) bool {
		if id != 100 && s.career != nil && time.Now().Before(s.career.saga.Enemy) {
			return true
		}
		for _, n := range s.visible {
			if int(n.data.ID) == q.Mob[i] && (n.dwarfOwner == s.selected.ObjectID || s.career != nil && s.careerOwns(n, id, time.Now())) {
				return true
			}
		}
		return false
	}
	switch s.journal[id] {
	case 0:
		return talk(0, "0-1", "accept")
	case 1:
		return talk(2, "2-1")
	case 2:
		return talk(1, "1-3")
	case 3:
		if s.count(7080) == 0 {
			switch s.journal[624] {
			case 0:
				return dwarfVisit(624, 31521, "02")
			case 1:
				if s.count(7202) < 50 {
					return huntForCourse(21319)
				}
				if s.count(7203) < 50 {
					return huntForCourse(21314)
				}
				return huntForCourse(21321, 21317)
			case 2:
				return dwarfVisit(624, 31521, "05")
			}
		}
		if extra := int32(q.Item[11]); extra > 0 && s.count(extra) == 0 {
			return s.gather(m, extra)
		}
		return talk(1, "1-4")
	case 4:
		return talk(2, "2-2")
	case 5:
		return talk(5, "5-1")
	case 6:
		return huntForCourse(27214, 27215, 27216)
	case 7:
		return talk(6, "6-1")
	case 8:
		if live(0) {
			return fight(0)
		}
		return talk(7, "7-1")
	case 9:
		return talk(7, "7-2")
	case 10:
		side := id % 2
		for i := int32(0); i < 5; i++ {
			if s.count(7211+i) > 0 || s.journal[605] > 0 {
				side = 0
				break
			}
			if s.count(7221+i) > 0 || s.journal[611] > 0 {
				side = 1
				break
			}
		}
		return talk(3, "3-5", fmt.Sprintf("3-%d", 6+side))
	case 11, 12:
		if s.count(7081) == 0 {
			return s.wisdomStep(s.journal[id] == 12)
		}
		return talk(3, "3-8")
	case 13:
		return talk(8, "8-1")
	case 14:
		return talk(11, "11-9")
	case 15:
		if live(1) {
			return fight(1)
		}
		return huntForCourse(21646, 21647, 21648, 21649, 21650, 21651)
	case 16:
		return talk(9, "9-1")
	case 17:
		if id == 100 && s.sagaAlly || id != 100 && s.career.saga.Hits == 15 && time.Now().Before(s.career.saga.Ally) {
			return talk(4, "4-1", "4-3")
		}
		if live(2) {
			return fight(2)
		}
		return talk(10, "10-1")
	case 18:
		return talk(10, "10-2")
	case 19:
		return talk(0, "0-2")
	case 20:
		return talk(0)
	}
	return courseStep{}
}

func (s *play) wisdomStep(other bool) courseStep {
	q, mob := int32(605), int32(21350)
	if other {
		q, mob = 611, 21324
	}
	r := routeFor(q)
	eligible := false
	for i := int32(0); i < 5; i++ {
		if s.count(r.mark+i) > 0 {
			eligible = true
		}
	}
	if !eligible {
		if s.journal[q] == 0 {
			return dwarfVisit(q, r.agent, "04")
		}
		if s.count(r.badge) < 100 {
			return huntForCourse(mob, mob+1, mob+3, mob+4, mob+5)
		}
		return questActions(q, r.agent, fmt.Sprintf("%d-12.html", r.agent))
	}
	q += 4
	switch s.journal[q] {
	case 0:
		return questActions(q, r.agent, fmt.Sprintf("%d-02.html", r.agent))
	case 1, 3:
		return dwarfVisit(q, r.shaman, "")
	case 2:
		if s.wisdomAlert == q {
			return dwarfVisit(q, r.shaman, "")
		}
		if s.count(1661) == 0 {
			return courseStep{npc: 30004, key: true}
		}
		return questActions(q, r.chest, "open_box")
	}
	return courseStep{}
}
