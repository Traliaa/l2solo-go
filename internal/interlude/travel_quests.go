// Adapted from Living Worlds CT0 0.1.27 quests 6–10. See NOTICE.
package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	intoWorld    = "Q00010_IntoTheWorld"
	travelerMark = 7570
	giranScroll  = 7559
)

type travelQuest struct {
	name                                       string
	id, race, start, sender, recipient, letter int32
}

var travelQuests = [...]travelQuest{
	{"Q00006_StepIntoTheFuture", 6, 0, 30006, 30033, 30311, 7571},
	{"Q00007_ATripBegins", 7, 1, 30146, 30148, 30154, 7572},
	{"Q00008_AnAdventureBegins", 8, 2, 30134, 30355, 30144, 7573},
	{"Q00009_IntoTheCityOfHumans", 9, 3, 30583, 30571, 30576, 0},
	{intoWorld, 10, 4, 30533, 30520, 30650, 7574},
}

// The same NPC filenames also occur in Letters of Love and What Women Want.
func (q travelQuest) key(npc int32, suffix string) string {
	return fmt.Sprintf("%s/%d-%s", q.name, npc, suffix)
}

func (q travelQuest) action(npc int32, suffix string) string {
	return fmt.Sprintf("Script %s %d-%s.htm", q.name, npc, suffix)
}

func (q travelQuest) entry() string {
	if q.id == 9 {
		return q.key(q.start, "00")
	}
	if q.id == 10 {
		return q.key(q.start, "01")
	}
	return q.key(q.start, "02")
}
func (q travelQuest) lastStage() int32 {
	if q.id == 9 {
		return 2
	}
	if q.id == 10 {
		return 4
	}
	return 3
}

type travelLink struct {
	npc      int32
	from, to string
}

func (p *gamePack) loadTravelQuests(root, dir string) error {
	for _, q := range travelQuests {
		if _, err := os.Stat(filepath.Join(dir, q.name)); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		pages := map[int32]string{q.start: "01 02 03 04 05 06", q.sender: "01 02 03", q.recipient: "01 02 03"}
		links := []travelLink{{q.start, "02", "03"}, {q.sender, "01", "02"}, {q.recipient, "01", "02"}, {q.start, "05", "06"}}
		items := []int32{q.letter, travelerMark, giranScroll}
		switch q.id {
		case 6:
			pages[q.sender] += " 04"
			pages[q.recipient] += " 03a"
		case 7:
			pages[q.start] += " 01a"
		case 8:
			pages[q.recipient] = "01 02"
		case 10:
			pages = map[int32]string{q.start: "01 01a 02 03 04 05", q.sender: "01 02 02a 03 04 04a", q.recipient: "01 02 03 04"}
			links = []travelLink{{q.start, "01", "02"}, {q.sender, "01", "02"}, {q.recipient, "01", "02"}, {q.sender, "03", "04"}, {q.start, "04", "05"}}
		case 9:
			pages = map[int32]string{q.start: "00 00a 01 01a", q.sender: "00 01 01a", q.recipient: "00 01"}
			links = []travelLink{{q.start, "00", "01"}, {q.sender, "00", "01"}, {q.recipient, "00", "01"}}
			items = []int32{travelerMark, 7126}
		}
		missing := map[int32]bool{q.start: true, q.sender: true, q.recipient: true}
		for _, cell := range p.npcs {
			for _, n := range cell {
				d := n.data
				if pages[d.ID] == "" {
					continue
				}
				if d.ID == 30144 && d.pages[0] == "" {
					html, err := pathHTML(filepath.Join(root, "data/scripts/ai/others/HealerTrainer/30144.html"))
					if err != nil {
						return err
					}
					if d.pages == nil {
						d.pages = map[int]string{}
					}
					d.pages[0] = html
				}
				if (d.ID == 30154 || d.ID == 30520) && d.pages[0] == "" {
					if err := d.loadPagesFrom(filepath.Join(root, "data"), "villagemaster"); err != nil {
						return err
					}
				}
				delete(missing, d.ID)
				if !hasBypass(d.pages[0], "Script") {
					return fmt.Errorf("missing quest link at NPC %d", d.ID)
				}
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("missing quest %d NPCs: %v", q.id, missing)
		}
		for npc, list := range pages {
			for _, suffix := range strings.Fields(list) {
				key := q.key(npc, suffix)
				page, err := pathHTML(filepath.Join(dir, key+".htm"))
				if err != nil {
					return err
				}
				p.stories[key] = page
			}
		}
		for _, link := range links {
			key := q.key(link.npc, link.from)
			if !hasBypass(p.stories[key], q.action(link.npc, link.to)) {
				return fmt.Errorf("missing quest link in %s", key)
			}
		}
		for _, id := range items {
			d, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			p.defs[id] = d
		}
	}
	return nil
}

func (s *play) travelDialog(cmd string) (bool, error) {
	n := s.serviceNPC()
	if n == nil {
		return false, nil
	}
	npc := n.data.ID
	for _, q := range travelQuests {
		// The village menu also handles overlapping jobs at Harne and Roselyn.
		if s.game.darkPages[q.id] != nil {
			continue
		}
		if npc != q.start && npc != q.sender && npc != q.recipient {
			continue
		}
		stage := s.journal[q.id]
		if s.game.stories[q.entry()] == "" {
			continue
		}
		if cmd == "Script" {
			// Let other quests complete their current handoff at shared NPCs.
			if npc == 30006 && s.journal[1] == 1 || npc == 30033 && s.journal[1] == 3 || npc == 30146 && s.journal[2] == 1 {
				continue
			}
			if npc == 30533 && (s.journal[221] > 0 && dwarfClass(221, s.selected.ClassID) ||
				s.journal[231] > 0 && dwarfClass(231, s.selected.ClassID)) {
				continue
			}
			if npc == 30520 && s.journal[5] > 0 && s.count(redstoneBeer) == 0 {
				continue
			}
			if npc == 30144 && (s.journal[348] > 0 || s.journal[103] > 0) && stage != 2 {
				continue
			}
			if npc != q.start && stage <= 0 {
				continue
			}
			if stage != 2 && (npc == 30311 && s.journal[212] > 0 || npc == 30154 && s.journal[217] > 0) {
				continue
			}
		} else if !strings.HasPrefix(cmd, "Script "+q.name+" ") {
			continue
		}
		if !s.ownsCharacter() || n != s.pageSource || !hasBypass(s.page, cmd) {
			return true, s.send(packet{37})
		}
		t := s.base()
		step := q.talk(npc, stage, t.level, t.race, cmd, s.count(q.letter))
		return true, s.applyStoryStep(n, q.id, step)
	}
	return false, nil
}

func (q travelQuest) talk(npc, stage, level, race int32, cmd string, lettersHeld int32) storyStep {
	page := func(suffix string) storyStep { return storyPage(q.key(npc, suffix)) }
	if stage == -1 {
		return storyPage("alreadycompleted")
	}
	if q.id == 10 {
		return q.dwarfTravel(npc, stage, level, race, cmd, lettersHeld)
	}
	if q.id == 9 {
		return q.orcTalk(npc, stage, level, race, cmd)
	}
	switch npc {
	case q.start:
		switch stage {
		case 0:
			if race != q.race {
				return page("01")
			}
			if level < 3 {
				if q.id == 7 {
					return page("01a")
				}
				return page("01")
			}
			if cmd == q.action(npc, "03") {
				return storyStep{page: q.key(npc, "03"), next: 1}
			}
			return page("02")
		case 1, 2:
			return page("04")
		case 3:
			if cmd == q.action(npc, "06") {
				return storyStep{page: q.key(npc, "06"), next: -1, give: giranScroll, amount: 1}
			}
			return page("05")
		}
	case q.sender:
		switch stage {
		case 1:
			if cmd == q.action(npc, "02") && lettersHeld == 0 {
				return storyStep{page: q.key(npc, "02"), next: 2, give: q.letter, amount: 1}
			}
			return page("01")
		case 2:
			return page("03")
		case 3:
			if q.id == 6 {
				return page("04")
			}
		}
	case q.recipient:
		switch stage {
		case 2:
			if cmd == q.action(npc, "02") {
				if lettersHeld == 0 && q.id == 6 {
					return page("03")
				}
				return storyStep{page: q.key(npc, "02"), next: 3, take: q.letter}
			}
			return page("01")
		case 3:
			if q.id == 6 {
				return page("03a")
			}
			// The 0.1.27 archive omits Harne's optional 30144-03.htm.
			if q.id == 8 {
				return storyPage("noquest")
			}
			return page("03")
		}
	}
	return storyPage("noquest")
}

func (q travelQuest) orcTalk(npc, stage, level, race int32, cmd string) storyStep {
	accept := cmd == q.action(npc, "01")
	key := q.key(npc, "01")
	switch npc {
	case q.start:
		if stage == 0 {
			if race != q.race || level < 3 {
				return storyPage(q.key(npc, "00a"))
			}
			if accept {
				return storyStep{page: key, next: 1}
			}
			return storyPage(q.key(npc, "00"))
		}
		if stage == 1 {
			return storyPage(q.key(npc, "01a"))
		}
	case q.sender:
		if stage == 1 {
			if accept {
				return storyStep{page: key, next: 2}
			}
			return storyPage(q.key(npc, "00"))
		}
		if stage == 2 {
			return storyPage(q.key(npc, "01a"))
		}
	case q.recipient:
		if stage == 2 {
			if accept {
				return storyStep{page: key, next: -1, give: 7126, amount: 1}
			}
			return storyPage(q.key(npc, "00"))
		}
	}
	return storyPage("noquest")
}

func (q travelQuest) dwarfTravel(npc, stage, level, race int32, cmd string, held int32) storyStep {
	page := func(suffix string) storyStep { return storyPage(q.key(npc, suffix)) }
	switch npc {
	case q.start:
		switch stage {
		case 0:
			if level < 3 || race != q.race {
				return page("01a")
			}
			if cmd == q.action(npc, "02") {
				return storyStep{page: q.key(npc, "02"), next: 1}
			}
			return page("01")
		case 1, 2, 3:
			return page("03")
		case 4:
			if cmd == q.action(npc, "05") {
				return storyStep{page: q.key(npc, "05"), next: -1, give: travelerMark, amount: 1}
			}
			return page("04")
		}
	case q.sender:
		switch stage {
		case 1:
			if cmd == q.action(npc, "02") && held == 0 {
				return storyStep{page: q.key(npc, "02"), next: 2, give: q.letter, amount: 1}
			}
			return page("01")
		case 2:
			return page("02a")
		case 3:
			if cmd == q.action(npc, "04") {
				return storyStep{page: q.key(npc, "04"), next: 4}
			}
			return page("03")
		case 4:
			return page("04a")
		}
	case q.recipient:
		if stage == 2 {
			if cmd == q.action(npc, "02") {
				return storyStep{page: q.key(npc, "02"), next: 3, take: q.letter}
			}
			return page("01")
		}
		if stage > 2 {
			return page("04")
		}
	}
	return storyPage("noquest")
}
