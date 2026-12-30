// Adapted from CT0 0.1.27 Q00045–Q00049. See NOTICE.
package interlude

import (
	"fmt"
	"path/filepath"
)

func homeQuest(id int32) bool { return id >= 45 && id <= 49 }

type homeStep struct{ npc, page, event, take, give int32 }

var homeSteps = [...]homeStep{
	{30097, 2, 3, 0, 7563},
	{30094, 1, 2, 7563, 7568},
	{30097, 5, 6, 7568, 7564},
	{30090, 1, 2, 7564, 7567},
	{30097, 8, 9, 7567, 7565},
	{30116, 1, 2, 7565, 7566},
	{30097, 11, 12, 7566, 0},
}

func (x *dwarfStep) home(race int32) {
	x.page = ""
	if x.stage < 0 || x.stage >= int32(len(homeSteps)) {
		return
	}
	if x.stage == 0 {
		if x.n != 30097 {
			return
		}
		if race != x.q-45 || x.level < 3 {
			x.page = "30097-01a.htm"
			return
		}
		if !x.has(travelerMark) {
			x.page = "30097-01.htm"
			return
		}
	}
	step := homeSteps[x.stage]
	if x.n != step.npc {
		if x.n == 30097 {
			x.page = wolfFile(x.n, 4+3*(x.stage/2))
		} else {
			for i, v := range homeSteps {
				if v.npc == x.n && int32(i) < x.stage {
					x.page = wolfFile(x.n, 3)
					break
				}
			}
		}
		return
	}
	x.page = wolfFile(x.n, step.page)
	if x.action != wolfFile(x.n, step.event) {
		return
	}
	x.page = x.action
	// Java advances before takeItems. Missing quest cargo does not block
	// a valid event. The locked journal determines which event can run.
	if step.take != 0 && x.has(step.take) {
		x.swap(-step.take)
	}
	if step.give != 0 {
		x.swap(step.give)
		x.stage++
	} else {
		x.clear(travelerMark)
		x.swap(7554 + x.q - 45)
		x.stage = -1
	}
}

func (p *gamePack) loadHome(root string, q dwarfQuest, pages map[string]string, extra map[int32]bool) error {
	for _, step := range homeSteps {
		extra[step.npc] = true
		if !hasBypass(pages[wolfFile(step.npc, step.page)], "Script "+q.name+" "+wolfFile(step.npc, step.event)) {
			return fmt.Errorf("quest %d missing link at %d/%d", q.id, step.npc, step.page)
		}
	}
	reward := 7554 + q.id - 45
	for _, id := range []int32{travelerMark, 7563, 7564, 7565, 7566, 7567, 7568, reward} {
		if _, ok := p.defs[id]; !ok {
			d, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			p.defs[id] = d
		}
	}
	if d := p.defs[reward]; d.handler != "ItemSkills" || d.shotSkill != 2214 || d.shotLevel != q.id-44 {
		return fmt.Errorf("quest %d invalid return scroll %d", q.id, reward)
	}
	return nil
}

func loadDustinMenu(dir string, n *npc) error {
	h, err := pathHTML(filepath.Join(dir, "scripts/ai/others/HealerTrainer/30116.html"))
	if err != nil {
		return err
	}
	if n.data.pages == nil {
		n.data.pages = map[int]string{}
	}
	n.data.pages[0] = h
	return nil
}

func (s *play) homeRace(class int32) int32 {
	if s.activeSlot > 0 {
		class = s.baseClass
	}
	return s.game.classes[class].race
}
