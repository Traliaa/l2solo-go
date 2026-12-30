package interlude

import (
	"fmt"
	"os"
	"path/filepath"
)

func (p *gamePack) loadDarkRepeat(root string) error {
	wanted := map[int32]bool{}
	for _, q := range darkRepeatRoutes() {
		dir := filepath.Join(root, "data/scripts/quests", q.name)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		q.pages = map[int32]string{}
		for i := int32(0); i <= 7; i++ {
			if i == 0 && !q.darkOnly || i > 0 && i < q.start-2 || i > q.start+2 && q.limit != 0 {
				continue
			}
			h, err := pathHTML(filepath.Join(dir, q.file(i)))
			if err != nil {
				return err
			}
			q.pages[i] = h
		}
		if !hasBypass(q.pages[q.start-1], q.link(q.start)) {
			return fmt.Errorf("missing quest %d start", q.id)
		}
		if q.limit == 0 {
			for _, i := range []int32{4, 5} {
				if !hasBypass(q.pages[i], q.link(6)) || !hasBypass(q.pages[i], q.link(7)) {
					return fmt.Errorf("missing quest %d choice %d", q.id, i)
				}
			}
		}
		for _, id := range append([]int32{q.item, q.second}, q.rewards...) {
			if id == 0 {
				continue
			}
			d, ok := p.defs[id]
			if !ok {
				var err error
				d, err = p.readItem(root, id)
				if err != nil {
					return err
				}
			}
			if id == q.item || id == q.second {
				if !d.stackable || d.category != 3 || d.slot != -1 {
					return fmt.Errorf("invalid trophy %d", id)
				}
				d.noSale = true
			}
			p.defs[id] = d
		}
		wanted[q.npc] = true
		for mob := range q.chances {
			wanted[mob] = true
		}
		if p.darkRepeat == nil {
			p.darkRepeat = map[int32]*darkRepeatQuest{}
		}
		p.darkRepeat[q.id] = q
	}
	if len(wanted) == 0 {
		return nil
	}
	if err := p.appendProfessionSpawns(root, wanted); err != nil {
		return err
	}
	for _, cell := range p.npcs {
		for _, n := range cell {
			if wanted[n.data.ID] && (n.monster() || hasBypass(n.data.pages[0], "Script")) {
				delete(wanted, n.data.ID)
			}
		}
	}
	if len(wanted) > 0 {
		return fmt.Errorf("missing dark quest spawns or menus: %v", wanted)
	}
	return nil
}
