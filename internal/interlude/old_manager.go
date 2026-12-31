// Adapted from CT0 0.1.27 Q00114_ResurrectionOfAnOldManager. See NOTICE.
package interlude

import (
	"fmt"
	"strings"
	"time"
)

const (
	managerYumi    = 32041
	managerWendy   = 32047
	managerStone   = 32046
	managerBox     = 32050
	managerNewyear = 31961
	managerGolem   = 27318
)

// Store the Java choice and talk flags in the existing durable quest stage.
// Only the low two digits are exposed as the client's condition.
type managerState struct{ cond, choice, talk int32 }

func managerDecode(stage int32) managerState {
	return managerState{stage % 100, stage / 100 % 10, stage / 1000}
}
func (m managerState) stage() int32     { return m.cond + 100*m.choice + 1000*m.talk }
func (m *managerState) advance(c int32) { m.cond, m.talk = c, 0 }

func (x *dwarfStep) oldManager() {
	x.page = ""
	if managerCondition(x.stage) < 0 {
		return
	}
	m := managerDecode(x.stage)
	if x.action == "kill" {
		if x.n == managerGolem && m.cond == 10 {
			m.advance(11)
			x.stage = m.stage()
		}
		return
	}
	if x.stage == 0 {
		if x.n != managerYumi {
			return
		}
		switch {
		case x.level < 49 || !x.pavelDone:
			x.page = "32041-00.htm"
		case x.action == "talk":
			x.page = "32041-01.htm"
		case x.action == "32041-02.htm":
			x.page = x.action
			x.stage = 1
		}
		return
	}
	if x.action == "talk" {
		x.page = m.dialogue(x)
	} else if strings.HasPrefix(x.action, fmt.Sprintf("%d-", x.n)) && strings.HasSuffix(x.action, ".htm") {
		// dwarfDialog already checked the exact link against the live NPC page.
		x.page = x.action
		m.event(x)
	}
	if m.cond == -1 {
		x.stage = -1
	} else {
		x.stage = m.stage()
	}
}

func (m *managerState) dialogue(x *dwarfStep) string {
	c, t := m.cond, m.talk
	page := func(i int32) string { return wolfFile(x.n, i) }
	switch x.n {
	case managerYumi:
		switch c {
		case 1:
			if t == 1 {
				return page(6)
			}
			return page(2)
		case 2:
			return page(8)
		case 3, 4, 5:
			return page([]int32{9, 11, 18}[t])
		case 6:
			return page(21)
		case 9, 12, 16:
			return page(22)
		case 17:
			return page(26)
		case 19:
			return page(27 + t)
		case 20:
			return page(36)
		case 21:
			return page(33)
		case 22, 26:
			m.advance(27)
			return page(34)
		case 27:
			return page(35)
		}
	case managerWendy:
		switch c {
		case 2:
			if t == 3 {
				return page(4)
			}
			return page(1)
		case 3:
			return page(9)
		case 4, 5:
			return "32047-09a.htm"
		case 6:
			switch m.choice {
			case 1:
				if t == 1 {
					return page(20)
				}
				return page(10)
			case 2:
				return "32047-10a.htm"
			case 3:
				return page([]int32{14, 15, 20}[t])
			}
		case 7:
			return page([]int32{14, 15, 20}[t])
		case 8:
			return page(30)
		case 9, 16:
			return page(27)
		case 10:
			return "32047-14a.htm"
		case 11:
			return "32047-16a.htm"
		case 12:
			return "32047-18a.htm"
		case 13:
			return page(23)
		case 14:
			return page(24)
		case 15:
			m.advance(16)
			return page(26)
		case 20:
			return page(35)
		case 26:
			return page(40)
		}
	case managerBox:
		if c == 13 {
			return page(1 + 2*t)
		}
		if c == 14 {
			return page(5)
		}
	case managerStone:
		switch c {
		case 17:
			if x.has(8090) {
				x.swap(-8090, 8091)
				m.advance(18)
			}
		case 18:
			return page(1)
		case 19:
			return page(2)
		case 27:
			return page(3)
		}
	case managerNewyear:
		if c == 21 {
			return page(1)
		}
		if c == 22 {
			return page(3)
		}
	}
	return ""
}

func (m *managerState) event(x *dwarfStep) {
	c := m.cond
	switch x.action {
	case "32041-06.htm":
		if c == 1 {
			m.talk = 1
		}
	case "32041-07.htm":
		if c == 1 && m.talk == 1 {
			m.advance(2)
		}
	case "32047-01.htm":
		if c == 2 && m.talk == 3 {
			x.page = "32047-04.htm"
		}
	case "32047-02.htm":
		if c == 2 {
			m.talk |= 1
		}
	case "32047-03.htm":
		if c == 2 {
			m.talk |= 2
		}
	case "32047-05.htm", "32047-06.htm", "32047-07.htm":
		if c == 2 && m.talk == 3 {
			m.choice = map[string]int32{"32047-05.htm": 1, "32047-06.htm": 2, "32047-07.htm": 3}[x.action]
			m.advance(m.choice + 2)
		}
	case "32041-10.htm":
		if c >= 3 && c <= 5 {
			x.page = []string{"32041-10.htm", "32041-10a.htm", "32041-10b.htm"}[c-3]
		}
	case "32041-11.htm":
		if c >= 3 && c <= 5 {
			m.talk = 1
		}
	case "32041-18.htm":
		if c >= 3 && c <= 5 && m.talk == 1 {
			m.talk = 2
		}
	case "32041-20.htm":
		if c >= 3 && c <= 5 && m.talk == 2 {
			m.advance(6)
		}
	case "32047-13.htm":
		if c == 6 && m.choice == 1 {
			m.advance(7)
		}
	case "32047-13a.htm":
		if c == 6 && m.choice == 2 {
			m.advance(10)
		}
	case "32047-15a.htm":
		if c == 10 {
			x.spawn = managerGolem
		}
	case "32047-17a.htm":
		if c == 11 {
			m.advance(12)
		}
	case "32047-15.htm":
		if (c == 7 || c == 6 && m.choice == 3) && m.talk == 0 {
			m.talk = 1
		}
	case "32047-20.htm", "32047-30.htm":
		if c == 6 || c == 7 || c == 8 {
			m.talk = 2
		}
	case "32047-23.htm":
		if (c == 7 || c == 6 && m.choice == 3) && m.talk == 2 {
			m.advance(13)
		}
	case "32047-33.htm":
		if c == 7 {
			m.advance(8)
		} else if c == 8 {
			m.advance(9)
			x.page = "32047-34.htm"
		}
	case "32047-34.htm":
		// 11 -> 28 -> 29 -> 30 -> 33 -> 34 can bypass condition 7.
		// The Java event at 33 leaves condition 6 unchanged on this path.
		if c == 8 || c == 6 && m.choice == 1 && m.talk == 2 {
			m.advance(9)
		}
	case "32050-02.htm":
		if c == 13 {
			m.talk = 1
		}
	case "32050-04.htm":
		if c == 13 && m.talk == 1 {
			x.swap(8287)
			m.advance(14)
		}
	case "32047-25.htm":
		if c == 14 && x.has(8287) {
			x.swap(-8287)
			m.advance(15)
		}
	case "32041-25.htm":
		if c == 9 || c == 12 || c == 16 {
			x.swap(8090)
			m.advance(17)
		}
	case "32046-02.htm":
		if c == 18 {
			m.advance(19)
		}
	case "32041-28.htm":
		if c == 19 && m.talk == 0 && x.has(8091) {
			x.swap(-8091)
			m.talk = 1
		}
	case "32041-31.htm":
		if c == 19 && m.choice > 1 {
			x.page = "32041-37.htm"
		}
	case "32041-36.htm":
		if c == 19 && m.talk == 1 && m.choice == 1 {
			m.advance(20)
		}
	case "32041-32.htm":
		if c == 19 && m.talk == 1 {
			x.swap(8288)
			m.advance(21)
		}
	case "31961-02.htm":
		if c == 21 && x.has(8288) {
			x.swap(-8288, 8289)
			m.advance(22)
		}
	case "32047-38.htm":
		if c == 20 {
			if x.count(57) < 3000 {
				x.page = "32047-39.htm"
				return
			}
			x.delta[57] -= 3000
			x.swap(8289)
			m.advance(26)
		}
	case "32046-06.htm":
		if c == 27 {
			m.advance(-1)
		}
	}
}

// Use the existing owner-bound temporary spawn registry as the live flag.
// A restart removes the guardian, so condition 10 permits summoning it again.
func (s *play) managerGuardian(x *dwarfStep) {
	w := &s.game.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	for n, end := range w.live {
		if n.dwarfOwner == s.actor.id && n.data.ID == managerGolem && now.Before(end) {
			if x.action == "abort" {
				delete(w.live, n)
			} else {
				x.page = "32047-19a.htm"
			}
			return
		}
	}
	if x.spawn != managerGolem {
		return
	}
	n := s.game.spawnTemporaryLocked(s.game.dwarves.summons[managerGolem], point{96977, -110625, -3322}, now.Add(15*time.Minute))
	n.dwarfOwner = s.actor.id
	n.hate = map[*participant]int64{s.actor: 999}
}

func managerCondition(stage int32) int32 {
	if stage <= 0 {
		return stage
	}
	m := managerDecode(stage)
	valid := false
	switch m.cond {
	case 1:
		valid = m.choice == 0 && m.talk <= 1
	case 2:
		valid = m.choice == 0 && m.talk <= 3
	case 3, 4, 5:
		valid = m.choice == m.cond-2 && m.talk <= 2
	case 6:
		valid = m.choice >= 1 && m.choice <= 3 && m.talk <= 2
	case 7, 8:
		valid = m.choice == 1 && m.talk <= 2
	case 9, 20, 26:
		valid = m.choice == 1 && m.talk == 0
	case 10, 11, 12:
		valid = m.choice == 2 && m.talk == 0
	case 13:
		valid = (m.choice == 1 || m.choice == 3) && m.talk <= 1
	case 14, 15, 16:
		valid = (m.choice == 1 || m.choice == 3) && m.talk == 0
	case 17, 18, 21, 22, 27:
		valid = m.choice >= 1 && m.choice <= 3 && m.talk == 0
	case 19:
		valid = m.choice >= 1 && m.choice <= 3 && m.talk <= 1
	}
	if !valid {
		return -2
	}
	return m.cond
}

func (p *gamePack) loadManager(root string, q dwarfQuest, pages map[string]string, extra map[int32]bool) error {
	for id, last := range map[int32]int32{managerYumi: 37, managerNewyear: 3, managerWendy: 40, managerBox: 5, managerStone: 6} {
		extra[id] = true
		for i := int32(1); i <= last; i++ {
			if pages[wolfFile(id, i)] == "" {
				return fmt.Errorf("quest 114 missing page %d/%d", id, i)
			}
		}
	}
	for _, name := range []string{"32041-00", "32041-10a", "32041-10b", "32047-09a", "32047-10a", "32047-11a", "32047-12a", "32047-13a", "32047-14a", "32047-15a", "32047-16a", "32047-17a", "32047-18a", "32047-19a", "32047-20a"} {
		if pages[name+".htm"] == "" {
			return fmt.Errorf("quest 114 missing page %s", name)
		}
	}
	for _, link := range [][2]string{{"32041-01", "32041-02"}, {"32047-14a", "32047-15a"}, {"32047-16a", "32047-17a"}, {"32041-24", "32041-25"}, {"32046-05", "32046-06"}} {
		if !hasBypass(pages[link[0]+".htm"], "Script "+q.name+" "+link[1]+".htm") {
			return fmt.Errorf("quest 114 missing link %s", link[0])
		}
	}
	return p.northernItems(root, 8090, 8091, 8287, 8288, 8289)
}
