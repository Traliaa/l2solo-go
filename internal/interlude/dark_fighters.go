// Adapted from CT0 0.1.27 Q00410, Q00411 and DarkElfChange1. See NOTICE.
package interlude

import (
	"fmt"
	"path/filepath"
	"strings"
)

const (
	palusName      = "Q00410_PathOfThePalusKnight"
	assassinName   = "Q00411_PathOfTheAssassin"
	palusScript    = "Script " + palusName + " "
	assassinScript = "Script " + assassinName + " "
	darkScript     = "Script DarkElfChange1"
)

var (
	palusPath    = fighterStep{parent: 31, class: 32, level: 20, coupon: 8869, tree: "1stClass/PalusKnight.xml", proofs: []int32{1244}, low: 15}
	assassinPath = fighterStep{parent: 31, class: 35, level: 20, coupon: 8869, tree: "1stClass/Assassin.xml", proofs: []int32{1252}, low: 19}
)

func darkNPC(id int32) int32 {
	switch id {
	case 30329, 30422:
		return 410
	case 30416, 30419, 30382:
		return 411
	}
	return 0
}
func darkMob(id int32) bool { return id == 20049 || id == 20369 || id == 27036 }

func (s fighterState) dark(q int32, e pathEvent, class, level int32) (fighterState, string) {
	if s.stage == 0 {
		id, prof, script, wrong, low := int32(30329), int32(32), palusScript, "03", "02"
		if q == 411 {
			id, prof, script, wrong, low = 30416, 35, assassinScript, "02", "03"
		}
		if e.npc != id {
			return s, ""
		}
		if e.cmd == "Script" {
			return s, "01"
		}
		ask := script + fmt.Sprintf("%d-05.htm", id)
		if e.cmd != ask && (q != 410 || e.cmd != palusScript+"30329-06.htm") {
			return s, ""
		}
		switch {
		case class == prof:
			return s, "02a"
		case class != 31:
			return s, wrong
		case level < 19:
			return s, low
		case s.items[len(elvenItems[q])-1] != 0:
			return s, "04"
		case s.items != (pathItems{}):
			return s, ""
		case q == 410 && e.cmd == ask:
			return s, "05"
		}
		s.stage = 1
		s.items[0] = 1
		if q == 410 {
			return s, "06"
		}
		return s, "05"
	}
	if class != 31 {
		return s, ""
	}
	if q == 410 {
		return s.palus(e)
	}
	return s.assassin(e)
}

func (s fighterState) palus(e pathEvent) (fighterState, string) {
	i := &s.items
	switch e.npc {
	case 20049:
		if e.cmd == pathKill && s.stage == 1 && i[0] == 1 && i[1] < 13 {
			i[1]++
			if i[1] == 13 {
				s.stage = 2
			}
		}
	case 20038, 20043:
		if e.cmd == pathKill && s.stage == 4 && i[3] == 1 {
			if e.npc == 20038 {
				i[4] = 1
			} else if i[5] < 5 {
				i[5]++
			}
			if i[4] == 1 && i[5] == 5 {
				s.stage = 5
			}
		}
	case 30329:
		if e.cmd == palusScript+"30329-10.htm" && s.stage == 2 && i[0] == 1 && i[1] == 13 {
			s.stage = 3
			i[0], i[1], i[2] = 0, 0, 1
			return s, "10"
		}
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 1:
			if i[1] == 0 {
				return s, "07"
			}
			return s, "08"
		case 2:
			return s, "09"
		case 3, 4, 5:
			return s, "12"
		case 6:
			if i[6] == 1 && i[7] == 0 {
				s = fighterState{}
				s.items[7] = 1
				return s, "11"
			}
		}
	case 30422:
		if e.cmd == palusScript+"30422-02.htm" && s.stage == 3 && i[2] == 1 {
			s.stage = 4
			i[2], i[3] = 0, 1
			return s, "02"
		}
		if e.cmd == palusScript+"30422-06.htm" && s.stage == 5 && i[3] == 1 && i[4] == 1 && i[5] == 5 {
			s.stage = 6
			i[3], i[4], i[5], i[6] = 0, 0, 0, 1
			return s, "06"
		}
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 3:
			return s, "01"
		case 4:
			if i[4] == 0 || i[5] == 0 {
				return s, "03"
			}
			return s, "04"
		case 5:
			return s, "05"
		case 6:
			return s, "06"
		}
	}
	return s, ""
}

func (s fighterState) assassin(e pathEvent) (fighterState, string) {
	i := &s.items
	switch e.npc {
	case 20369:
		if e.cmd == pathKill && s.stage == 3 && i[2] == 1 && i[3] < 10 {
			i[3]++
			if i[3] == 10 {
				s.stage = 4
			}
		}
	case 27036:
		if e.cmd == pathKill && s.stage == 5 && i[4] == 0 {
			s.stage = 6
			i[4] = 1
		}
	case 30416:
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 1:
			return s, "11"
		case 2:
			return s, "07"
		case 3, 4:
			return s, "08"
		case 5:
			return s, "09"
		case 6:
			return s, "10"
		case 7:
			if i[5] == 1 && i[6] == 0 {
				s = fighterState{}
				s.items[6] = 1
				return s, "06"
			}
		}
	case 30419:
		if s.stage == 1 && i[0] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case assassinScript + "30419-02.htm":
				return s, "02"
			case assassinScript + "30419-03.htm":
				return s, "03"
			case assassinScript + "30419-04.htm":
				return s, "04"
			case assassinScript + "30419-05.htm":
				s.stage = 2
				i[0], i[1] = 0, 1
				return s, "05"
			case assassinScript + "30419-06.htm":
				return s, "06"
			}
		}
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 2:
			return s, "07"
		case 3, 4:
			return s, "10"
		case 5:
			return s, "11"
		case 6:
			if i[4] == 1 {
				s.stage = 7
				i[4], i[5] = 0, 1
				return s, "08"
			}
		case 7:
			return s, "09"
		}
	case 30382:
		if s.stage == 2 && i[1] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case assassinScript + "30382-02.htm":
				return s, "02"
			case assassinScript + "30382-03.htm":
				s.stage = 3
				i[1], i[2] = 0, 1
				return s, "03"
			case assassinScript + "30382-04.htm":
				return s, "04"
			}
		}
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 3:
			if i[3] == 0 {
				return s, "05"
			}
			return s, "06"
		case 4:
			if i[2] == 1 && i[3] == 10 {
				s.stage = 5
				i[2], i[3] = 0, 0
				return s, "07"
			}
		case 5:
			return s, "09"
		case 6, 7:
			return s, "08"
		}
	}
	return s, ""
}

func (p *gamePack) loadDarkMasters(root string) error {
	p.darkMasters = map[int32]map[string]string{}
	for _, id := range []int32{30290, 30297, 30462} {
		pages := map[string]string{}
		html, err := pathHTML(filepath.Join(root, "data", "html", "villagemaster", fmt.Sprintf("%d.htm", id)))
		if err != nil {
			return err
		}
		if !hasBypass(html, darkScript) {
			return fmt.Errorf("missing dark master menu %d", id)
		}
		pages[""] = html
		numbers := []int{1, 2, 3, 4, 5, 6, 7, 15, 16, 17, 18, 19, 20, 21, 22, 31, 32, 33}
		choices := []int{2, 5}
		if p.report.DarkMystics {
			numbers = append(numbers, 8, 9, 10, 11, 12, 13, 14, 23, 24, 25, 26, 27, 28, 29, 30)
			choices = append(choices, 9, 12)
		}
		for _, j := range numbers {
			file := fmt.Sprintf("%d-%02d.html", id, j)
			h, err := pathHTML(filepath.Join(root, "data", "scripts", "village_master", "DarkElfChange1", file))
			if err != nil {
				return err
			}
			pages[file] = h
		}
		for index, page := range choices {
			first := 1
			if index >= 2 {
				first = 8
			}
			file := fmt.Sprintf("%d-%02d.html", id, page)
			if !hasBypass(pages[fmt.Sprintf("%d-%02d.html", id, first)], darkScript+" "+file) || !hasBypass(pages[file], fmt.Sprintf("%s %d", darkScript, index)) {
				return fmt.Errorf("invalid dark promotion %s", file)
			}
		}
		p.darkMasters[id] = pages
	}
	return nil
}

func (s *play) darkTransfer(cmd string) error {
	n := s.serviceNPC()
	if n == nil || n != s.pageSource || n.id != s.target || !s.ownsCharacter() || !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	pages := s.game.darkMasters[n.data.ID]
	if pages == nil {
		return s.send(packet{37})
	}
	show := func(page int) error { return s.showPage(n, pages[fmt.Sprintf("%d-%02d.html", n.data.ID, page)]) }
	if cmd == darkScript {
		if s.activeSlot > 0 {
			return s.showPage(n, s.game.stories["noquest"])
		}
		switch s.selected.ClassID {
		case 31:
			return show(1)
		case 38:
			if !s.game.report.DarkMystics {
				return s.send(packet{37})
			}
			return show(8)
		case 32, 35, 39, 42:
			return show(32)
		case 33, 34, 36, 37, 40, 41, 43, 106, 107, 108, 109, 110, 111, 112:
			return show(31)
		default:
			return show(33)
		}
	}
	if s.selected.ClassID != 31 && (s.selected.ClassID != 38 || !s.game.report.DarkMystics) {
		return s.send(packet{37})
	}
	// DarkElfChange1 sends an index into CLASSES, not the target class ID.
	step, q := palusPath, 410
	switch cmd {
	case darkScript + " 0":
	case darkScript + " 1":
		step, q = assassinPath, 411
	case darkScript + " 2":
		step, q = darkWizardPath, 412
	case darkScript + " 3":
		step, q = shillienPath, 413
	default:
		return s.showPage(n, pages[strings.TrimPrefix(cmd, darkScript+" ")])
	}
	if step.parent != s.selected.ClassID {
		return s.send(packet{37})
	}
	proof := s.count(step.proofs[0]) > 0
	switch {
	case s.base().level < 20 && proof:
		return show(step.low + 1)
	case s.base().level < 20:
		return show(step.low)
	case !proof:
		return show(step.low + 2)
	case s.journal[q] != 0:
		return s.send(packet{37})
	}
	if err := s.promoteFighter(step); err != nil {
		return s.exchangeResult(err)
	}
	if err := s.send(packet{0x98}.ints(0).text("ItemSound.quest_fanfare_2").zero(24)); err != nil {
		return err
	}
	return show(step.low + 3)
}
