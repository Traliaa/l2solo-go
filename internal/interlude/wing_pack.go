// Adapted from the supplied CT0 0.1.27 Q00420_LittleWing. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const wingScript = "Script Q00420_LittleWing "

type wingPack struct {
	pages     map[string]string
	pets      [3]petTemplate
	mimyu     *npc
	adventure map[string]string
	striders  [3]petTemplate
	guards    map[*npc][]*npc
}

func (p *gamePack) petFor(id int32) *petTemplate {
	if p.dwarves != nil && p.dwarves.babies[id] != nil {
		return p.dwarves.babies[id]
	}
	if id == manacles && p.repent != nil {
		return &p.repent.pet
	}
	if id >= 4422 && id <= 4424 && p.report.BigAdventure {
		return &p.wing.striders[id-4422]
	}
	if id >= 4422 && id <= 4424 && p.striders[id-4422].npc != nil {
		return &p.striders[id-4422]
	}
	if id == collarID && p.wolf != nil {
		return &p.wolf.petTemplate
	}
	if id == collarID && p.careers != nil {
		return p.careers.wolf
	}
	if id >= 3500 && id <= 3502 && p.wing != nil {
		return &p.wing.pets[id-3500]
	}
	return nil
}

var wingMenus = map[int32]int32{30829: 4, 30608: 6, 30610: 14, 30711: 10, 30747: 15, 30748: 5, 30749: 5, 30750: 6, 30751: 6, 30752: 5}
var eggMobs = [5]int32{20580, 20233, 20551, 20270, 20202}

func wingHunt(id int32) bool {
	if id == 20231 || id >= 20589 && id <= 20599 {
		return true
	}
	for _, mob := range eggMobs {
		if id == mob {
			return true
		}
	}
	return false
}
func wingSpawn(id int32) bool {
	return wingHunt(id) || id == 30747 || id == 30749 || id == 30750 || id == 30751
}
func (p *gamePack) loadWing(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts", "quests", "Q00420_LittleWing")
	_, a := os.Stat(dir)
	_, b := os.Stat(filepath.Join(root, "data", "html", "petmanager", "30829.htm"))
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	if p.defs == nil || p.geo == nil {
		return errors.New("quest 420 requires equipment and geodata")
	}
	w := &wingPack{pages: map[string]string{}}
	for id, last := range wingMenus {
		for j := int32(1); j <= last; j++ {
			w.pages[wolfFile(id, j)] = ""
		}
	}
	w.pages["30747-14t.htm"] = ""
	for file := range w.pages {
		h, err := pathHTML(filepath.Join(dir, file))
		if err != nil {
			return err
		}
		w.pages[file] = h
	}
	for _, v := range [][3]int32{
		{30829, 1, 2}, {30610, 1, 2}, {30610, 2, 3}, {30610, 3, 4}, {30610, 4, 5}, {30610, 4, 6}, {30610, 10, 12}, {30610, 10, 13}, {30608, 2, 3}, {30608, 4, 5}, {30711, 1, 2}, {30711, 2, 3},
		{30747, 1, 2}, {30747, 2, 5}, {30747, 3, 4}, {30747, 4, 5}, {30747, 5, 7}, {30747, 6, 7}, {30747, 11, 12}, {30747, 12, 13}, {30747, 12, 14},
		{30748, 1, 2}, {30749, 1, 2}, {30750, 1, 2}, {30750, 4, 5}, {30751, 1, 2}, {30751, 2, 3}, {30752, 1, 2},
	} {
		if !hasBypass(w.pages[wolfFile(v[0], v[1])], wingScript+wolfFile(v[0], v[2])) {
			return fmt.Errorf("missing little wing link %v", v)
		}
	}
	for i, file := range []string{"12311_Hatchling_of_the_Wind.xml.json", "12312_Hatchling_of_the_Stars.xml.json", "12313_Hatchling_of_Twilight.xml.json"} {
		if err := p.loadPet(root, 3500+int32(i), 12311+int32(i), 35, file, &w.pets[i]); err != nil {
			return err
		}
	}
	for _, id := range append(questItemIDs(420, 3816, 16), 1870, 1871, 1873, 1875, 2130, 2131, 3499, 3912, 4038) {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		if id >= 3816 && id <= 3831 {
			if d.category != 3 || !d.stackable {
				return fmt.Errorf("bad quest 420 item %d", id)
			}
			d.noSale = true
		}
		if id == 3912 {
			d.slot, d.mask = -1, 0
		}
		p.defs[id] = d
	}
	p.wing = w
	p.report.LittleWing = true
	return nil
}
func (p *gamePack) checkWing(root string) error {
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			if wingMenus[id] != 0 {
				folder := "default"
				switch id {
				case 30829:
					folder = "petmanager"
				case 30711:
					folder = "guard"
				}
				if err := n.data.loadPagesFrom(filepath.Join(root, "data"), folder); err != nil {
					return err
				}
				if !hasBypass(n.data.pages[0], "Script") {
					return fmt.Errorf("missing little wing menu %d", id)
				}
				if id == 30747 {
					p.wing.mimyu = n
				}
			}
			seen[id] = true
		}
	}
	if p.report.BigAdventure {
		for id := int32(27185); id <= 27188; id++ {
			if !seen[id] {
				return fmt.Errorf("missing fairy tree %d", id)
			}
		}
	}
	for id := range wingMenus {
		if !seen[id] {
			return fmt.Errorf("missing little wing npc %d", id)
		}
	}
	for id := int32(20202); id <= 20599; id++ {
		if wingHunt(id) && !seen[id] {
			return fmt.Errorf("missing little wing hunt %d", id)
		}
	}
	return nil
}
