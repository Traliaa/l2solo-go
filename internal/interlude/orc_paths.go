// Adapted from CT0 0.1.27 Q00414 and Q00415. See NOTICE.
package interlude

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

func (s fighterState) orc(q int32, e pathEvent, class, level int32) (fighterState, string) {
	if s.stage == 0 {
		id, prof, script, wrong, low := int32(30570), int32(45), raiderScript, "03", "02"
		if q == 415 {
			id, prof, script, wrong, low = 30587, 47, monkScript, "02", "03"
		}
		if e.npc != id {
			return s, ""
		}
		if e.cmd == "Script" {
			return s, "01"
		}
		ask := script + fmt.Sprintf("%d-05.htm", id)
		if e.cmd != ask && (q != 415 || e.cmd != monkScript+"30587-06.htm") {
			return s, ""
		}
		switch {
		case class == prof:
			return s, "02a"
		case class != 44:
			return s, wrong
		case level < 19:
			return s, low
		case s.items[len(elvenItems[q])-1] != 0:
			return s, "04"
		case s.items != (pathItems{}):
			return s, ""
		case q == 415 && e.cmd == ask:
			return s, "05"
		}
		s.stage = 1
		if q == 414 {
			s.items[1] = 1
			return s, "05"
		}
		s.items[0] = 1
		return s, "06"
	}
	if class != 44 {
		return s, ""
	}
	if q == 414 {
		return s.raider(e)
	}
	return s.monk(e)
}

func (s fighterState) raider(e pathEvent) (fighterState, string) {
	i := &s.items
	if e.cmd == pathKill {
		if e.roll < 0 {
			return s, ""
		}
		switch e.npc {
		case 20320:
			// The first goblin always gives blood. The 21st must spawn a leader.
			if s.stage == 1 && i[1] == 1 && e.roll < 20 {
				if i[0] <= int32(e.roll) {
					i[0]++
				} else {
					i[0] = 0
				}
			}
		case 27045:
			if s.stage == 1 && i[1] == 1 && i[2] < 10 {
				i[2]++
				if i[2] == 10 {
					s.stage = 2
				}
			}
		case 27054:
			if s.stage == 3 && i[3] == 1 && i[4] == 1 && i[5] < 2 && e.roll < 2 {
				i[5]++
				if i[5] == 2 {
					s.stage = 4
				}
			}
		case 27320:
			if s.stage == 6 && e.roll < 6 {
				i[6] = 1
				s.stage = 7
			}
		}
		return s, ""
	}
	switch e.npc {
	case 30570:
		if s.stage == 2 && i[1] == 1 && i[2] == 10 {
			switch e.cmd {
			case raiderScript + "30570-07a.htm":
				s.stage = 3
				i[1], i[2], i[3], i[4] = 0, 0, 1, 1
				return s, "07a"
			case raiderScript + "30570-07b.htm":
				s.stage = 5
				i[1], i[2] = 0, 0
				return s, "07b"
			}
		}
		if e.cmd == "Script" {
			switch s.stage {
			case 1:
				return s, "06"
			case 2:
				return s, "07"
			case 3, 4:
				return s, "08"
			case 5:
				return s, "07b"
			}
		}
	case 30501:
		if e.cmd == "Script" && i[3] == 1 && i[4] == 1 {
			if s.stage == 3 {
				if i[5] > 0 {
					return s, "02"
				}
				return s, "01"
			}
			if s.stage == 4 && i[5] == 2 {
				return fighterState{items: pathItems{7: 1}}, "03"
			}
		}
	case 31978:
		if s.stage == 5 {
			switch e.cmd {
			case raiderScript + "31978-02.htm":
				return s, "02"
			case raiderScript + "31978-03.htm":
				s.stage = 6
				return s, "03"
			case "Script":
				return s, "01"
			}
		}
		if e.cmd == "Script" {
			if s.stage == 6 {
				return s, "04"
			}
			if s.stage == 7 && i[6] == 1 {
				return fighterState{items: pathItems{7: 1}}, "05"
			}
		}
	}
	return s, ""
}

// Slots 0..21 are items 1593..1614. Slots 22 and 23 hold Aren's trophies.
func (s fighterState) monkKill(e pathEvent) fighterState {
	i := &s.items
	switch s.stage {
	case 2, 4, 6:
		j := int(s.stage/2) - 1
		if e.npc == [3]int32{20479, 20478, 20415}[j] && i[1+j] == 1 && i[7+j] < 5 {
			i[7+j]++
			if i[7+j] == 5 {
				i[1+j], i[7+j], i[4+j] = 0, 0, 1
				s.stage++
			}
		}
	case 11:
		if i[14] != 1 {
			return s
		}
		for j, id := range []int32{20017, 20359, 20024, 20014} {
			if e.npc == id && i[16+j] < 3 {
				i[16+j]++
				if i[16] == 3 && i[17] == 3 && i[18] == 3 && i[19] == 3 {
					clear(i[16:20])
					i[14], i[15] = 0, 1
					s.stage = 12
				}
			}
		}
	case 15:
		if (e.npc == 20478 || e.npc == 20476) && e.roll == 0 && i[22] < 6 {
			i[22]++
			if i[22] == 6 {
				s.stage = 16
			}
		}
	case 17:
		if e.npc == 21118 {
			i[23] = 1
			s.stage = 18
		}
	}
	return s
}
func (s fighterState) monk(e pathEvent) (fighterState, string) {
	if e.cmd == pathKill {
		return s.monkKill(e), ""
	}
	i := &s.items
	talk := e.cmd == "Script"
	switch e.npc {
	case 30587:
		if s.stage == 8 && i[11] == 1 && i[10] == 1 {
			switch e.cmd {
			case monkScript + "30587-09a.htm":
				s.stage = 9
				i[11], i[12] = 0, 1
				return s, "09a"
			case monkScript + "30587-09b.htm":
				s.stage = 14
				i[11] = 0
				return s, "09b"
			}
		}
		if talk {
			switch {
			case s.stage == 1:
				return s, "07"
			case s.stage < 8:
				return s, "08"
			case s.stage == 8:
				return s, "09"
			case s.stage == 9:
				return s, "10"
			default:
				return s, "11"
			}
		}
	case 30590:
		if !talk {
			return s, ""
		}
		page := fmt.Sprintf("%02d", min(s.stage, 9))
		switch s.stage {
		case 1, 3, 5, 7:
			slot := []int{0, 4, 5, 6}[s.stage/2]
			if i[slot] != 1 {
				return s, ""
			}
			i[slot] = 0
			if s.stage == 7 {
				i[10], i[11] = 1, 1
			} else {
				i[1+s.stage/2] = 1
			}
			s.stage++
		}
		return s, page
	case 30501:
		if !talk {
			return s, ""
		}
		switch s.stage {
		case 9:
			if i[12] == 1 {
				s.stage = 10
				i[12], i[13] = 0, 1
				return s, "01"
			}
		case 10:
			return s, "02"
		case 11, 12:
			return s, "03"
		case 13:
			if i[10] == 1 && i[20] == 1 && i[21] == 1 {
				return fighterState{items: pathItems{24: 1}}, "04"
			}
		}
	case 30591:
		if !talk {
			return s, ""
		}
		switch s.stage {
		case 10:
			if i[13] == 1 {
				s.stage = 11
				i[13], i[14] = 0, 1
				return s, "01"
			}
		case 11:
			return s, "02"
		case 12:
			if i[15] == 1 {
				s.stage = 13
				i[15], i[20], i[21] = 0, 1, 1
				return s, "03"
			}
		case 13:
			return s, "04"
		}
	case 32056:
		switch s.stage {
		case 14:
			switch e.cmd {
			case "Script":
				return s, "01"
			case monkScript + "32056-02.htm":
				return s, "02"
			case monkScript + "32056-03.htm":
				s.stage = 15
				return s, "03"
			}
		case 15:
			if talk {
				return s, "04"
			}
		case 16:
			if talk && i[22] == 6 {
				s.stage = 17
				i[22] = 0
				return s, "05"
			}
		case 17:
			if talk {
				return s, "06"
			}
		case 18:
			if talk && i[23] == 1 {
				s.stage = 19
				i[23] = 0
				return s, "07"
			}
		case 19:
			// Reopen the choice if the player disconnected after handing over the horn.
			if talk {
				return s, "07"
			}
			if e.cmd == monkScript+"32056-08.htm" {
				s.stage = 20
				return s, "08"
			}
		case 20:
			if talk {
				return s, "09"
			}
		}
	case 31979:
		if s.stage == 20 && i[10] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case monkScript + "31979-02.htm":
				return s, "02"
			case monkScript + "31979-03.htm":
				return fighterState{items: pathItems{24: 1}}, "03"
			case monkScript + "31979-04.htm":
				return s, "04"
			}
		}
	}
	return s, ""
}

func (s *play) orcKill(n *npc) error {
	id := n.data.ID
	q := int32(415)
	switch id {
	case 20320, 27045, 27054, 27320:
		q = 414
	case 20014, 20017, 20024, 20359, 20415, 20476, 20478, 20479, 21118:
	default:
		return nil
	}
	stage := s.journal[q]
	if stage <= 0 {
		return nil
	}
	if q == 415 {
		for _, v := range s.bag() {
			if v.EquippedSlot == 7 && v.def.weaponType != "DUALFIST" && v.def.weaponType != "FIST" {
				if err := s.fighterEvent(q, pathEvent{cmd: pathAbort}, nil); err != nil {
					return err
				}
				if s.journal[q] == 0 {
					return s.send(packet{0x98}.ints(0).text("ItemSound.quest_giveup").zero(24))
				}
				return nil
			}
		}
	}
	draw := s.pathDraw
	if draw == nil {
		draw = rand.IntN
	}
	e := pathEvent{npc: id, cmd: pathKill}
	switch {
	case id == 20320 && stage == 1:
		e.roll = draw(20)
	case id == 27054 && stage == 3 || id == 27320 && stage == 6:
		e.roll = draw(10)
	case stage == 15 && (id == 20476 || id == 20478):
		e.roll = draw(2)
	}
	return s.fighterEvent(q, e, n)
}

func (g *Game) spawnKuruka(pos point, now time.Time) {
	g.spirits.mu.Lock()
	defer g.spirits.mu.Unlock()
	g.spawnTemporaryLocked(g.kuruka, pos, now.Add(5*time.Minute))
}

const kasmanMenu = `<html><body>Prefect Kasman:<br><a action="bypass Script Q00414_PathOfTheOrcRaider select">Path to an Orc Raider</a><br><a action="bypass Script Q00415_PathOfTheOrcMonk select">Path to a Monk</a></body></html>`

func (s *play) orcDialog(n *npc, cmd string) (bool, error) {
	var q int32
	switch n.data.ID {
	case 30570, 31978:
		q = 414
	case 30587, 30590, 30591, 32056, 31979:
		q = 415
	case 30501:
		a, b := s.journal[414], s.journal[415]
		raider, monk := a == 3 || a == 4, b >= 9 && b <= 13
		if !raider && !monk {
			return false, nil
		}
		if raider {
			q = 414
		} else {
			q = 415
		}
		if raider && monk {
			switch cmd {
			case "Script":
				return true, s.showPage(n, kasmanMenu)
			case raiderScript + "select", monkScript + "select":
				if s.page != kasmanMenu {
					return true, s.send(packet{37})
				}
				if cmd == monkScript+"select" {
					q = 415
				}
				cmd = "Script"
			default:
				return true, s.send(packet{37})
			}
		}
	default:
		return false, nil
	}
	return true, s.fighterEvent(q, pathEvent{npc: n.data.ID, cmd: cmd}, n)
}

func (s *play) orcTransfer(cmd string) error {
	n := s.serviceNPC()
	if n == nil || n != s.pageSource || n.id != s.target || !s.ownsCharacter() || !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	pages := s.game.orcMasters[n.data.ID]
	if pages == nil {
		return s.send(packet{37})
	}
	show := func(page int) error { return s.showPage(n, pages[fmt.Sprintf("%d-%02d.htm", n.data.ID, page)]) }
	if cmd == orcScript {
		switch s.selected.ClassID {
		case 44, 45, 47:
			return show(1)
		case 49, 50:
			if s.game.report.ShamanScavenger {
				return show(6)
			}
			return s.send(packet{37})
		default:
			return show(23)
		}
	}
	var step fighterStep
	var q int32
	switch cmd {
	case orcScript + " 50":
		step, q = shamanPath, 416
	case orcScript + " 45":
		step, q = raiderPath, 414
	case orcScript + " 47":
		step, q = monkPath, 415
	default:
		return s.showPage(n, pages[strings.TrimPrefix(cmd, orcScript+" ")])
	}
	if s.selected.ClassID == 50 || s.selected.ClassID == 45 || s.selected.ClassID == 47 {
		return show(9)
	}
	if s.selected.ClassID != step.parent {
		return s.send(packet{37})
	}
	proof := s.count(step.proofs[0]) == 1
	switch {
	case s.base().level < 20 && proof:
		return show(step.low)
	case s.base().level < 20:
		return show(step.low + 1)
	case !proof:
		return show(step.low + 2)
	case s.journal[q] != 0:
		return s.send(packet{37})
	}
	if err := s.promoteFighter(step); err != nil {
		return s.exchangeResult(err)
	}
	return show(step.low + 3)
}
