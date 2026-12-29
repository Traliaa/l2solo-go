// Adapted from CT0 0.1.27 Q00421_LittleWingsBigAdventure. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const adventureName = "Q00421_LittleWingsBigAdventure"
const adventureScript = "Script " + adventureName + " "

func fairyTree(id int32) bool { return id >= 27185 && id <= 27188 }
func (p *gamePack) loadAdventure(root string) error {
	dir := filepath.Join(root, "data", "scripts", "quests", adventureName)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if p.wing == nil {
		return errors.New("quest 421 requires Little Wing")
	}
	pages := map[string]string{}
	for id, last := range map[int32]int32{30610: 7, 30747: 18} {
		for i := int32(1); i <= last; i++ {
			name := wolfFile(id, i)
			h, err := pathHTML(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			pages[name] = h
		}
	}
	for _, pair := range [][3]int32{{30610, 4, 6}, {30747, 1, 2}, {30747, 4, 5}, {30747, 5, 7}, {30747, 7, 8}, {30747, 7, 9}, {30747, 7, 10}, {30747, 8, 7}, {30747, 9, 7}, {30747, 10, 7}} {
		if !hasBypass(pages[wolfFile(pair[0], pair[1])], adventureScript+wolfFile(pair[0], pair[2])) {
			return fmt.Errorf("missing quest 421 link %v", pair)
		}
	}
	for i, f := range []string{"12526_Wind_Strider.xml.json", "12527_Star_Strider.xml.json", "12528_Twilight_Strider.xml.json"} {
		if err := p.loadPet(root, 4422+int32(i), 12526+int32(i), 55, f, &p.wing.striders[i]); err != nil {
			return fmt.Errorf("strider %d: %w", i, err)
		}
	}
	d, err := p.readItem(root, 4325)
	if err != nil {
		return err
	}
	if d.category != 3 || !d.stackable {
		return errors.New("invalid Fairy Leaf")
	}
	d.noSale = true
	p.defs[4325] = d
	p.wing.adventure = pages
	p.report.BigAdventure = true
	return nil
}
