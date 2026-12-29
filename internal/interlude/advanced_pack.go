package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const witchName = "Q00229_TestOfWitchcraft"
const scholarName = "Q00214_TrialOfTheScholar"

var darkAvenger = fighterStep{parent: 4, class: 6, level: 40, coupon: 8870, tree: "2ndClass/DarkAvenger.xml", script: "ElfHumanFighterChange2", proofs: []int32{2633, 2734, 3307}, first: 9, low: 52}

type advancedPack struct {
	wizardPages map[string]string
	pages       map[string]string
	zeruel      *npcData
}

func advancedQuest(id int32) int32 {
	switch id {
	case 30063, 30098, 30110, 30314, 30417, 30435, 30476, 30188, 30630, 30631, 30632, 30633:
		return 229
	case 30070, 30071, 30103, 30111, 30115, 30230, 30316, 30458, 30461, 30608, 30609, 30610, 30611, 30612:
		return 214
	}
	return 0
}
func advancedMob(id int32) int32 {
	switch id {
	case 20557, 20565, 20577, 20578, 20579, 20580, 20581, 20582, 20601, 20602, 27099, 27100, 27101:
		return 229
	case 20068, 20158, 20201, 20235, 20279, 20269, 20552, 20554, 20567:
		return 214
	}
	return 0
}
func advancedHTML(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(b) == 0 || len(b) > 16384 || !utf8.Valid(b) || len(packet{}.text(string(b)))+9 > 16384 {
		return "", fmt.Errorf("invalid page %s", path)
	}
	return string(b), nil
}
func (p *gamePack) loadAdvanced(root, dir string) error {
	if !p.report.PaladinTrials || !p.report.WizardQuest || p.classes[4].class != 4 {
		return fmt.Errorf("requires Knight, Wizard and Paladin trials")
	}
	a := p.advanced
	a.pages = map[string]string{}
	for id, last := range map[int32]int{30070: 6, 30071: 7, 30103: 7, 30111: 15, 30115: 7, 30230: 4, 30316: 5, 30458: 4, 30461: 14, 30608: 18, 30609: 15, 30610: 15, 30611: 6, 30612: 8, 30063: 5, 30098: 5, 30110: 10, 30188: 5, 30314: 4, 30417: 6, 30435: 5, 30476: 4, 30630: 22, 30631: 1, 30632: 1, 30633: 3} {
		q := witchName
		if advancedQuest(id) == 214 {
			q = scholarName
		}
		for i := 1; i <= last; i++ {
			suffixes := []string{fmt.Sprintf("%02d", i)}
			if id == 30461 && i == 4 || id == 30630 && i == 8 {
				suffixes = append(suffixes, suffixes[0]+"a")
			}
			for _, suffix := range suffixes {
				key := fmt.Sprintf("%d-%s.htm", id, suffix)
				page, err := advancedHTML(filepath.Join(dir, "scripts/quests", q, key))
				if err != nil {
					return err
				}
				a.pages[key] = page
			}
		}
	}
	if err := p.loadFighterTree(filepath.Join(root, "data/stats/players"), darkAvenger); err != nil {
		return err
	}
	for _, num := range []int{13, 14, 15, 52, 53, 54, 55} {
		name := fmt.Sprintf("30109-%02d.htm", num)
		page, err := advancedHTML(filepath.Join(dir, "scripts/village_master", darkAvenger.script, name))
		if err != nil {
			return err
		}
		for _, m := range p.fighters {
			if m.class == 5 {
				m.pages[name] = page
			}
		}
	}
	for _, span := range [][2]int32{{2674, 2720}, {3029, 3029}, {3307, 3335}} {
		for id := span[0]; id <= span[1]; id++ {
			if id == 2712 {
				continue
			}
			d, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			p.defs[id] = d
		}
	}
	data := filepath.Join(root, "data")
	rows, err := readXMLNPCBatch(filepath.Join(data, "stats/npcs/27100-27199.xml"))
	if err != nil {
		return err
	}
	var resist bowResistanceTable
	for _, d := range rows {
		if d.ID == 27101 && d.Type == "Monster" && d.validMonster() {
			d.armed, err = p.monsterArmed(root, d.Equipment.RightHand)
			if err != nil {
				return err
			}
			if err = resist.apply(data, d); err != nil {
				return err
			}
			a.zeruel = d
		}
	}
	if a.zeruel == nil {
		return fmt.Errorf("missing Zeruel")
	}
	seen := map[int32]bool{}
	for _, cell := range p.npcs {
		for _, n := range cell {
			id := n.data.ID
			seen[id] = true
			if advancedQuest(id) == 0 || strings.Contains(n.data.pages[0], `"bypass Script"`) {
				continue
			}
			files, err := filepath.Glob(filepath.Join(dir, "html", "*", fmt.Sprintf("%d.htm", id)))
			if id == 30188 || id == 30476 {
				files = []string{filepath.Join(dir, "scripts/ai/others/HealerTrainer", fmt.Sprintf("%d.html", id))}
			}
			if err != nil || len(files) != 1 {
				return fmt.Errorf("missing menu %d", id)
			}
			page, err := advancedHTML(files[0])
			if err != nil {
				return err
			}
			if !strings.Contains(page, `"bypass Script"`) {
				return fmt.Errorf("missing Script %d", id)
			}
			if n.data.pages == nil {
				n.data.pages = map[int]string{}
			}
			n.data.pages[0] = page
		}
	}
	// The pack spawns Shackle 20235 only. 20279 is a second accepted ID.
	for id := int32(20000); id <= 30633; id++ {
		if (advancedQuest(id) != 0 || advancedMob(id) != 0 && id != 27101 && id != 20279) && !seen[id] {
			return fmt.Errorf("missing advanced spawn %d", id)
		}
	}
	if err := p.loadNecromancer(root, dir); err != nil {
		return err
	}
	p.report.AdvancedTrials = true
	return nil
}
