// Adapted from CT0 Living Worlds 0.1.27 Q00021. See NOTICE.
package interlude

import (
	"fmt"
	"strings"
	"time"
)

// Check every link as well as pages entered directly by the script.
func validateForest(q dwarfQuest, pages map[string]string) error {
	for file, h := range pages {
		for _, part := range strings.Split(h, "Script "+q.name+" ")[1:] {
			target, _, _ := strings.Cut(part, "\"")
			if pages[target] == "" {
				return fmt.Errorf("quest %d missing %s from %s", q.id, target, file)
			}
		}
	}
	return nil
}

func (x *dwarfStep) hiddenTruth() {
	x.page = ""
	if x.action != "talk" {
		// Only the current NPC's displayed bypass may enter a dialogue branch.
		switch x.action {
		case "31522-02.htm":
			if x.n != 31522 || x.stage != 0 || x.level < 63 {
				return
			}
			x.stage = 1
		case "31523-03.htm":
			if x.n != 31523 || x.stage != 1 {
				return
			}
			x.stage, x.spawn = 2, 31524
		case "31524-06.htm":
			if x.n != 31524 || x.stage != 2 {
				return
			}
			x.stage, x.spawn = 3, 31525
		case "end_walk":
			if x.n == 31525 && x.stage == 3 {
				x.stage = 103
			}
			return
		case "31526-14.htm":
			if x.n != 31526 || x.stage != 5 || x.has(7140) {
				return
			}
			x.stage = 6
			x.swap(7140)
		case "31328-05.htm":
			if x.n != 31328 || x.stage != 7 || !x.has(7140) || x.has(7141) {
				return
			}
			x.stage = -1
			x.swap(-7140, 7141)
		default:
			if !strings.HasPrefix(x.action, fmt.Sprintf("%d-", x.n)) || !strings.HasSuffix(x.action, ".htm") {
				return
			}
		}
		x.page = x.action
		return
	}
	cond := dwarfCond(21, x.stage)
	switch x.n {
	case 31522:
		switch {
		case cond > 0:
			x.page = "31522-05.htm"
		case x.level < 63:
			x.page = "31522-03.htm"
		default:
			x.page = "31522-01.htm"
		}
	case 31523:
		if cond == 1 {
			x.page = "31523-01.htm"
		} else if cond > 1 {
			x.page = "31523-04.htm"
			if cond <= 3 {
				x.spawn = 31524
			}
		}
	case 31524:
		switch {
		case cond == 2:
			x.page = "31524-01.htm"
		case cond == 3:
			x.page, x.spawn = "31524-07.htm", 31525
		case cond > 3:
			x.page = "31524-07a.htm"
		}
	case 31525:
		switch x.stage {
		case 3:
			x.page = "31525-01.htm"
		case 103, 4:
			x.page, x.stage = "31525-02.htm", 4
		}
	case 31526:
		switch {
		case x.stage == 103 || x.stage == 4:
			x.page, x.stage = "31526-01.htm", 5
		case cond == 5:
			x.page = "31526-10.htm"
		case cond > 5:
			x.page = "31526-15.htm"
		}
	case 31348, 31349, 31350:
		if (cond == 6 || cond == 7) && x.has(7140) {
			x.page = fmt.Sprintf("%d-01.htm", x.n)
			if cond == 6 {
				// Stage 600 + mask records the distinct priests visited at condition 6.
				mask := max(0, x.stage-600) | 1<<(x.n-31348)
				if mask == 7 {
					x.stage = 7
				} else {
					x.stage = 600 + mask
				}
			}
		}
	case 31328:
		if cond == 7 && x.has(7140) {
			x.page = "31328-01.htm"
		}
	}
}

type forestGuide struct {
	duke, page *npc
	started    time.Time
	step       int
}

func (s *play) forestSpeech(n *npc, q int32, index int) {
	line := strings.ReplaceAll(s.game.dwarves.forestLines[q][index], "%player%", s.selected.Name)
	s.game.broadcast(nil, n.location(), packet{2}.ints(n.id, 0, 1000000+n.data.ID).text(line))
}

func (s *play) startGuide(id int32, now time.Time) {
	w := &s.game.spirits
	w.mu.Lock()
	var speaker *npc
	index := 3
	defer func() {
		w.mu.Unlock()
		if speaker != nil {
			s.forestSpeech(speaker, 21, index)
		}
	}()
	g := &s.guide
	if id == 31524 {
		if now.Before(w.live[g.duke]) {
			return
		}
		g.duke = s.game.spawnTemporaryLocked(s.game.dwarves.summons[id], point{51432, -54570, -3136}, now.Add(5*time.Minute))
		g.duke.dwarfOwner = s.actor.id
		speaker = g.duke
	} else if !now.Before(w.live[g.page]) {
		g.page = s.game.spawnTemporaryLocked(s.game.dwarves.summons[id], point{51608, -54520, -3168}, now.Add(90*time.Second))
		g.page.dwarfOwner = s.actor.id
		speaker, index = g.page, 4
		g.started, g.step = now, 0
	}
}

func (s *play) endGuide() {
	if s.guide.duke == nil && s.guide.page == nil {
		return
	}
	w := &s.game.spirits
	w.mu.Lock()
	delete(w.live, s.guide.duke)
	delete(w.live, s.guide.page)
	w.mu.Unlock()
	s.guide = forestGuide{}
}

func (s *play) guideTick(now time.Time) error {
	g := &s.guide
	elapsed := now.Sub(g.started)
	if elapsed >= 90*time.Second {
		s.game.spirits.claim(g.page, now)
		g.page = nil
		return nil
	}
	points := [...]point{{51992, -54424, -3160}, {52328, -53400, -3160}, {51928, -51656, -3096}}
	for g.step < len(points) && elapsed >= [...]time.Duration{4, 9, 21}[g.step]*time.Second {
		to := points[g.step]
		g.page.moved.Store(&to)
		g.step++
		if g.step == 1 {
			s.forestSpeech(g.page, 21, 0)
		}
		if err := s.syncNPCs(); err != nil {
			return err
		}
	}
	if g.step == 3 && elapsed >= 39*time.Second && s.journal[21] == 3 && s.ownsCharacter() {
		if err := s.runDwarf(&dwarfStep{q: 21, n: 31525, action: "end_walk"}); err != nil {
			return err
		}
		g.step++
		s.forestSpeech(g.page, 21, 1)
	}
	if g.step == 4 && elapsed >= 86*time.Second {
		s.forestSpeech(g.page, 21, 2)
		g.step++
	}
	return nil
}
