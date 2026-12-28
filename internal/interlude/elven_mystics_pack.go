package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var mageMasters = []int32{30037, 30070, 30289, 32095, 32098}

func (p *gamePack) loadMagePages(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts", "quests")
	_, a := os.Stat(filepath.Join(dir, mageName))
	_, b := os.Stat(filepath.Join(dir, oracleName))
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	if p.pathPages == nil || !p.report.ElvenPaths {
		return errors.New("missing shared path pack")
	}
	for _, v := range []struct{ id, max int }{
		{30414, 27}, {30157, 4}, {30371, 4}, {30423, 3}, {30293, 9}, {30424, 9}, {30428, 6},
	} {
		name := mageName
		if mageNPC(int32(v.id)) == 409 {
			name = oracleName
		}
		for j := 0; j <= v.max; j++ {
			suffix := fmt.Sprintf("%02d", j)
			if j == 0 {
				if v.id != 30293 && v.id != 30414 {
					continue
				}
				suffix = "02a"
			}
			if v.id == 30414 && (j == 12 || j >= 21 && j <= 23) {
				continue
			}
			file := fmt.Sprintf("%d-%s.htm", v.id, suffix)
			html, err := pathHTML(filepath.Join(dir, name, file))
			if err != nil {
				return err
			}
			p.pathPages[file] = html
		}
	}
	for from, commands := range map[string][]string{
		"30414-01": {mageScript + "30414-06.htm"},
		"30157-01": {mageScript + "30157-02.htm"},
		"30371-01": {mageScript + "30371-02.htm"},
		"30293-01": {oracleScript + "30293-05.htm"},
		"30424-01": {oracleScript + "30424-08.htm"},
		"30424-08": {spawnLizards}, "30424-09": {spawnLizards},
		"30428-01": {oracleScript + "30428-02.htm", oracleScript + "30428-03.htm"},
		"30428-02": {spawnTamil}, "30428-03": {spawnTamil},
	} {
		for _, cmd := range commands {
			if !hasBypass(p.pathPages[from+".htm"], cmd) {
				return fmt.Errorf("missing mage choice on %s", from)
			}
		}
	}
	for _, g := range gemTasks {
		for _, file := range []string{"30414-06.htm", "30414-11.htm"} {
			if !hasBypass(p.pathPages[file], mageScript+"30414-"+g.choice+".htm") {
				return fmt.Errorf("missing gem on %s", file)
			}
		}
	}
	p.report.ElvenMystics = true
	return nil
}
func (p *gamePack) enableMages(root string) error {
	dir := filepath.Join(root, "data")
	for class, name := range map[int32]string{26: "ElvenWizard", 29: "ElvenOracle"} {
		t, err := p.mysticTemplate(root, name, class)
		if err != nil {
			return err
		}
		if t == nil {
			return fmt.Errorf("missing %s", name)
		}
		p.classes[class] = *t
	}
	p.mageMasters = map[int32]map[string]string{}
	for _, id := range mageMasters {
		pages := map[string]string{}
		html, err := pathHTML(filepath.Join(dir, "html", "villagemaster", fmt.Sprintf("%d.htm", id)))
		if err != nil {
			return err
		}
		if !hasBypass(html, levianScript) {
			return fmt.Errorf("missing master menu %d", id)
		}
		pages[""] = html
		for _, j := range []int{8, 9, 10, 11, 12, 13, 14, 26, 27, 28, 29, 30, 31, 32, 33} {
			file := fmt.Sprintf("%d-%02d.htm", id, j)
			h, err := pathHTML(filepath.Join(dir, "scripts", "village_master", "ElfHumanWizardChange1", file))
			if err != nil {
				return err
			}
			pages[file] = h
		}
		for page, class := range map[int]int{9: 26, 12: 29} {
			file := fmt.Sprintf("%d-%02d.htm", id, page)
			if !hasBypass(pages[fmt.Sprintf("%d-08.htm", id)], levianScript+" "+file) || !hasBypass(pages[file], fmt.Sprintf("%s %d", levianScript, class)) {
				return fmt.Errorf("invalid promotion %s", file)
			}
		}
		p.mageMasters[id] = pages
	}
	manuel, err := pathHTML(filepath.Join(dir, "scripts", "ai", "others", "HealerTrainer", "30293.html"))
	if err != nil {
		return err
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			if id == 30293 {
				n.data.pages[0] = manuel
			}
			if mageNPC(id) != 0 {
				if !hasBypass(n.data.pages[0], "Script") {
					return fmt.Errorf("missing mage menu %d", id)
				}
			} else if !mageHunt(id) && p.mageMasters[id] == nil {
				continue
			}
			seen[id] = true
		}
	}
	if len(seen) != 15 {
		return fmt.Errorf("missing mage spawns %v", seen)
	}
	rows, err := readXMLNPCBatch(filepath.Join(dir, "stats", "npcs", "27000-27099.xml"))
	if err != nil {
		return err
	}
	p.oracleMobs = map[int32]*npcData{}
	var resist bowResistanceTable
	for _, d := range rows {
		if !oracleMob(d.ID) {
			continue
		}
		if d.Type != "Monster" || !d.validMonster() {
			return fmt.Errorf("invalid oracle monster %d", d.ID)
		}
		d.armed, err = p.monsterArmed(root, d.Equipment.RightHand)
		if err != nil {
			return err
		}
		if err = resist.apply(dir, d); err != nil {
			return err
		}
		p.oracleMobs[d.ID] = d
	}
	if len(p.oracleMobs) != 4 {
		return errors.New("incomplete oracle monsters")
	}
	return nil
}
