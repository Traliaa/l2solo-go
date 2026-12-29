// Adapted from CT0 0.1.27 Q00422_RepentYourSins. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	repentName    = "Q00422_RepentYourSins"
	repentScript  = "Script " + repentName + " "
	blackJudge    = 30981
	manacles      = 4425
	spentManacles = 4426
)

type repentPack struct {
	pages     map[string]string
	craftPage string
	forge     map[int32]fishRow
	forgeList packet
	menu      string
	pet       petTemplate
}

var repentRoutes = [4]struct{ contact, mob, limit int32 }{
	{30668, 20039, 10}, {30597, 20494, 10}, {30612, 20193, 1}, {30718, 20561, 3},
}
var repentMaterials = map[int32]int32{1873: 10, 1877: 2, 1879: 10, 1880: 5, 1892: 1}

func repentHunt(id int32) bool {
	for _, r := range repentRoutes {
		if id == r.mob {
			return true
		}
	}
	return false
}
func (p *gamePack) loadRepent(root string) error {
	dir := filepath.Join(root, "data", "scripts")
	pages := filepath.Join(dir, "quests", repentName)
	menu := filepath.Join(dir, "ai", "others", "BlackJudge", "30981.html")
	_, a := os.Stat(pages)
	_, b := os.Stat(menu)
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	if p.report.JSONFiles == 0 || p.geo == nil || p.defs == nil {
		return errors.New("quest 422 requires JSON, equipment and geodata")
	}
	r := &repentPack{pages: map[string]string{}}
	var err error
	r.menu, err = pathHTML(menu)
	if err != nil {
		return err
	}
	for id, last := range map[int32]int32{30981: 20, 30300: 3, 30668: 4, 30597: 4, 30612: 4, 30718: 4} {
		for i := int32(1); i <= last; i++ {
			name := wolfFile(id, i)
			r.pages[name], err = pathHTML(filepath.Join(pages, name))
			if err != nil {
				return err
			}
		}
	}
	for num, links := range map[int32][]string{2: {"Start"}, 10: {"30981-11.htm"}, 13: {"Pk"}, 14: {"30981-17.htm"}, 16: {"Pk"}, 17: {"30981-19.htm", "Quit"}, 18: {"30981-19.htm", "Quit"}, 19: {"30981-11.htm"}} {
		for _, link := range links {
			if !hasBypass(r.pages[wolfFile(blackJudge, num)], repentScript+link) {
				return fmt.Errorf("missing Black Judge link %d/%s", num, link)
			}
		}
	}
	for _, id := range []int32{4326, 4327, 4328, 4329, 4330, 4331, 4426, 1873, 1877, 1879, 1880, 1892} {
		d, e := p.readItem(root, id)
		if e != nil {
			return e
		}
		if id >= 4326 {
			d.noSale = true
		}
		p.defs[id] = d
	}
	if err = p.loadPet(root, manacles, 12564, 15, "12564_Sin_Eater.xml.json", &r.pet); err != nil {
		return err
	}
	p.repent = r
	return p.loadPushkin(root)
}
func (p *gamePack) checkRepent() error {
	seen := map[int32]int{}
	for _, cell := range p.npcs {
		for _, n := range cell {
			id := n.data.ID
			if id == blackJudge {
				n.data.pages = map[int]string{0: p.repent.menu}
			}
			if repentHunt(id) || hasBypass(n.data.pages[0], "Script") {
				seen[id]++
			}
		}
	}
	for _, id := range []int32{blackJudge, 30668, 30597, 30612, 30718, 30300, 20039, 20494, 20193, 20561} {
		if seen[id] == 0 {
			return fmt.Errorf("missing quest 422 spawn or menu %d", id)
		}
	}
	p.report.RepentYourSins = true
	return nil
}
