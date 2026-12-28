// Adapted from CT0 0.1.27 Q00416, Q00417 and Toma. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	shamanName      = "Q00416_PathOfTheOrcShaman"
	scavengerName   = "Q00417_PathOfTheScavenger"
	shamanScript    = "Script " + shamanName + " "
	scavengerScript = "Script " + scavengerName + " "
	warehouseScript = "Script DwarfWarehouseChange1"
)

var (
	shamanPath    = fighterStep{parent: 49, class: 50, level: 20, coupon: 8869, proofs: []int32{1631}, low: 19}
	scavengerPath = fighterStep{parent: 53, class: 54, level: 20, coupon: 8869, tree: "1stClass/Scavenger.xml", proofs: []int32{1642}, low: 8}
)

func northernSpawn(id int32) bool {
	switch id {
	case 20335, 27319, 32090, 20403, 20508, 20777:
		return true
	}
	return false
}
func (p *gamePack) loadShamanScavenger(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts", "quests")
	_, a := os.Stat(filepath.Join(dir, shamanName))
	_, b := os.Stat(filepath.Join(dir, scavengerName))
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	if !p.report.OrcPaths {
		return errors.New("shaman requires OrcChange1 and orc hunts")
	}
	for q, name := range map[int32]string{416: shamanName, 417: scavengerName} {
		pages := map[string]string{}
		for _, v := range []struct {
			id, max int
			extra   string
		}{
			{30585, 13, "02a 11a 11b 11c"}, {30502, 7, ""}, {30592, 5, ""}, {30593, 6, ""}, {31979, 3, ""}, {32057, 5, ""}, {32090, 6, "01a 01b"},
			{30316, 5, ""}, {30517, 3, ""}, {30519, 15, ""}, {30524, 8, "02a"}, {30525, 3, ""}, {30538, 3, ""}, {30556, 4, "05a 05b 06a 06b 06c 07"}, {30557, 3, ""}, {31958, 2, ""},
		} {
			if northernNPC(int32(v.id)) != q {
				continue
			}
			suffixes := strings.Fields(v.extra)
			for j := 1; j <= v.max; j++ {
				suffixes = append(suffixes, fmt.Sprintf("%02d", j))
			}
			for _, suffix := range suffixes {
				file := fmt.Sprintf("%d-%s.htm", v.id, suffix)
				h, err := pathHTML(filepath.Join(dir, name, file))
				if err != nil {
					return err
				}
				pages[file] = h
			}
		}
		p.orcPages[q] = pages
	}
	for _, v := range []struct {
		id       int32
		from, to string
	}{
		{30585, "01", "05"}, {30585, "05", "06"}, {30585, "10", "11a"}, {30585, "11a", "11b 11c"},
		{30592, "01", "02"}, {30592, "02", "03"}, {30593, "01", "02"}, {30593, "02", "03"}, {30502, "06", "07"},
		{32057, "01", "02"}, {32057, "04", "05"}, {32090, "02", "03"}, {32090, "03", "04"},
		{30524, "01", "05"}, {30519, "01", "_1"}, {30519, "12", "_2"}, {30519, "05", "06 07"}, {30519, "08", "09 11"},
		{30556, "05a", "05b 06b"}, {30316, "01", "02 03"}, {30557, "01", "02"}, {30557, "02", "03"}, {31958, "01", "02"},
	} {
		q := northernNPC(v.id)
		script := shamanScript
		if q == 417 {
			script = scavengerScript
		}
		for _, to := range strings.Fields(v.to) {
			target := fmt.Sprintf("%d-%s.htm", v.id, to)
			if strings.HasPrefix(to, "_") {
				target = fmt.Sprintf("%d%s", v.id, to)
			}
			if !hasBypass(p.orcPages[q][fmt.Sprintf("%d-%s.htm", v.id, v.from)], script+target) {
				return fmt.Errorf("missing quest link %v", v)
			}
		}
	}
	p.report.ShamanScavenger = true
	return nil
}
func northernNPC(id int32) int32 {
	switch id {
	case 30585, 30502, 30592, 30593, 31979, 32057, 32090:
		return 416
	case 30316, 30517, 30519, 30524, 30525, 30538, 30556, 30557, 31958:
		return 417
	}
	return 0
}

func (p *gamePack) enableShamanScavenger(root string) error {
	dir := filepath.Join(root, "data")
	t, err := p.mysticTemplate(root, "OrcShaman", 50)
	if err != nil {
		return err
	}
	if t == nil {
		return errors.New("missing OrcShaman")
	}
	p.classes[50] = *t
	p.warehouseMasters = map[int32]map[string]string{}
	if err := p.loadDwarfMasters(dir, warehouseScript, 54, []int32{30498, 30503, 30594, 32092}); err != nil {
		return err
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			cmd, folder := "Script", ""
			switch {
			case p.warehouseMasters[id] != nil:
				cmd, folder = warehouseScript, "villagemaster"
			case northernNPC(id) == 0:
				continue
			case id == 30525 || id == 31958:
				folder = "villagemaster"
			case id == 30502:
				folder = "trainer"
			case id == 30316:
				folder = "warehouse"
			case id == 30517 || id == 30519:
				folder = "merchant"
			}
			if folder != "" {
				if err := n.data.loadPagesFrom(dir, folder); err != nil {
					return err
				}
			}
			if !hasBypass(n.data.pages[0], cmd) {
				return fmt.Errorf("missing quest menu %d (%s)", id, n.data.Type)
			}
			seen[id] = true
		}
	}
	if len(seen) != 19 {
		return fmt.Errorf("missing quest NPCs %v", seen)
	}
	p.pathSummons = map[int32]*npcData{}
	var resist bowResistanceTable
	for _, file := range []string{"27000-27099.xml", "30500-30599.xml"} {
		rows, e := readXMLNPCBatch(filepath.Join(dir, "stats", "npcs", file))
		if e != nil {
			return e
		}
		for _, d := range rows {
			switch d.ID {
			case 30556:
				h, e := pathHTML(filepath.Join(dir, "scripts", "ai", "areas", "DwarvenVillage", "Toma", "30556.htm"))
				if e != nil {
					return e
				}
				if d.Type != "Folk" || !hasBypass(h, "Script") {
					return errors.New("invalid Toma")
				}
				d.pages = map[int]string{0: h}
				p.tomaData = d
			case 27056, 27058:
				if d.Type != "Monster" || !d.validMonster() {
					return fmt.Errorf("invalid quest summon %d", d.ID)
				}
				d.armed, err = p.monsterArmed(root, d.Equipment.RightHand)
				if err != nil {
					return err
				}
				if err = resist.apply(dir, d); err != nil {
					return err
				}
				p.pathSummons[d.ID] = d
			}
		}
	}
	if p.tomaData == nil || len(p.pathSummons) != 2 {
		return errors.New("missing quest summons")
	}
	return nil
}
func (p *gamePack) loadDwarfMasters(dir, script string, class int32, ids []int32) error {
	for _, id := range ids {
		pages := map[string]string{}
		for _, j := range []int{1, 2, 3, 4, 5, 6, 8, 9, 10, 11} {
			file := fmt.Sprintf("%d-%02d.htm", id, j)
			h, e := pathHTML(filepath.Join(dir, "scripts", "village_master", strings.TrimPrefix(script, "Script "), file))
			if e != nil {
				return e
			}
			pages[file] = h
		}
		choice := fmt.Sprintf("%d-02.htm", id)
		if !hasBypass(pages[fmt.Sprintf("%d-01.htm", id)], script+" "+choice) || !hasBypass(pages[choice], fmt.Sprintf("%s %d", script, class)) {
			return fmt.Errorf("missing dwarf choice %d", id)
		}
		p.warehouseMasters[id] = pages
	}
	return nil
}
