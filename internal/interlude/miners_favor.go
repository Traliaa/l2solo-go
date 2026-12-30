// Adapted from Living Worlds CT0 0.1.27 Q00005_MinersFavor. See NOTICE.
package interlude

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	minersFavor  = "Q00005_MinersFavor"
	bolter       = 30554
	brunon       = 30526
	bolterList   = 1547
	miningBoots  = 1548
	minerPick    = 1549
	boomPowder   = 1550
	redstoneBeer = 1551
	bolterSocks  = 1552
)

func (p *gamePack) loadMinersFavor(root, dir string) error {
	folder := filepath.Join(dir, minersFavor)
	if _, err := os.Stat(folder); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	pages := map[int32]int{bolter: 6, 30517: 2, 30518: 2, 30520: 2, brunon: 3}
	for id, last := range pages {
		for i := 1; i <= last; i++ {
			key := fmt.Sprintf("%d-%02d", id, i)
			page, err := pathHTML(filepath.Join(folder, key+".htm"))
			if err != nil {
				return err
			}
			p.stories[key] = page
		}
	}
	for from, to := range map[string]string{"30554-02": "30554-03", "30554-04": "30554-05", "30526-01": "30526-02"} {
		if !hasBypass(p.stories[from], "Script "+minersFavor+" "+to+".htm") {
			return fmt.Errorf("missing quest 5 link from %s", from)
		}
	}
	for id := int32(bolterList); id <= bolterSocks; id++ {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		p.defs[id] = d
	}
	// Reed uses the village master directory despite his specialised NPC type.
	for _, cell := range p.npcs {
		for _, n := range cell {
			d := n.data
			if pages[d.ID] == 0 {
				continue
			}
			if d.ID == 30520 && d.pages[0] == "" {
				if err := d.loadPagesFrom(filepath.Join(root, "data"), "villagemaster"); err != nil {
					return err
				}
			}
			if !hasBypass(d.pages[0], "Script") {
				return fmt.Errorf("missing quest link at NPC %d", d.ID)
			}
			delete(pages, d.ID)
		}
	}
	if len(pages) > 0 {
		return fmt.Errorf("missing quest 5 NPCs: %v", pages)
	}
	// Necklace 906 is also loaded for Letters of Love.
	return nil
}

func (s *play) minersTalk(npc, level int32, event string) storyStep {
	stage := s.journal[5]
	if stage == -1 {
		return storyPage("alreadycompleted")
	}
	if npc == bolter {
		switch stage {
		case 0:
			if level < 2 {
				return storyPage("30554-01")
			}
			if event == "30554-03" {
				return storyStep{page: event, next: 1, give: bolterList, amount: 1}
			}
			return storyPage("30554-02")
		case 1:
			if event == "30554-05" {
				return storyPage(event)
			}
			if event == "" {
				return storyPage("30554-04")
			}
		case 2:
			if event == "" {
				return storyStep{page: "30554-06", next: -1, give: 906, amount: 1}
			}
		}
		return storyPage("noquest")
	}
	if stage < 1 || stage > 2 || s.count(bolterList) != 1 {
		return storyPage("noquest")
	}
	step := storyStep{next: 1, amount: 1}
	if npc == brunon {
		if stage == 2 || s.count(minerPick) > 0 {
			return storyPage("30526-03")
		}
		if event == "" {
			return storyPage("30526-01")
		}
		if event != "30526-02" || s.count(bolterSocks) != 1 {
			return storyPage("noquest")
		}
		step.page, step.take, step.give = event, bolterSocks, minerPick
	} else {
		item := map[int32]int32{30517: boomPowder, 30518: miningBoots, 30520: redstoneBeer}[npc]
		if item == 0 || event != "" {
			return storyPage("noquest")
		}
		if stage == 2 || s.count(item) > 0 {
			return storyPage(fmt.Sprintf("%d-02", npc))
		}
		step.page, step.give = fmt.Sprintf("%d-01", npc), item
	}
	for id := int32(miningBoots); id <= redstoneBeer; id++ {
		if id != step.give && s.count(id) != 1 {
			return step
		}
	}
	step.next = 2
	return step
}
