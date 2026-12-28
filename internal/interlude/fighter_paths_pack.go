// CT0 0.1.27 Q00401, Q00403 and ElfHumanFighterChange1. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	elfKnightName   = "Q00406_PathOfTheElvenKnight"
	elfScoutName    = "Q00407_PathOfTheElvenScout"
	elfKnightScript = "Script " + elfKnightName + " "
	elfScoutScript  = "Script " + elfScoutName + " "
	warriorName     = "Q00401_PathOfTheWarrior"
	rogueName       = "Q00403_PathOfTheRogue"
	warriorScript   = "Script " + warriorName + " "
	rogueScript     = "Script " + rogueName + " "
)

var (
	elfKnightPath = fighterStep{parent: 18, class: 19, level: 20, coupon: 8869, tree: "1stClass/ElvenKnight.xml", proofs: []int32{1204}, first: 11, low: 33}
	elfScoutPath  = fighterStep{parent: 18, class: 22, level: 20, coupon: 8869, tree: "1stClass/ElvenScout.xml", proofs: []int32{1217}, first: 11, low: 37}
	warriorPath   = fighterStep{parent: 0, class: 1, level: 20, coupon: 8869, tree: "1stClass/Warrior.xml", proofs: []int32{1145}, low: 21}
	roguePath     = fighterStep{parent: 0, class: 7, level: 20, coupon: 8869, tree: "1stClass/Rogue.xml", proofs: []int32{1190}, low: 29}
)

func pathWeapon(id int32) bool { return id == 1142 || id == 1181 || id == 1182 }
func pathMob(id int32) bool {
	switch id {
	case 20035, 20038, 20042, 20043, 20045, 20051, 20054, 20060, 27038:
		return true
	}
	return false
}
func (p *gamePack) fighterSpawn(id int32) bool {
	return p.wolf != nil && wolfExtra(id) || p.report.Artisan && (id == 32052 || artisanRat(id)) || p.report.ShamanScavenger && northernSpawn(id) || p.report.OrcPaths && orcFixed(id) || p.report.DarkMystics && darkMysticHunt(id) != 0 || p.report.DarkFighters && darkMob(id) || p.pathPages != nil && pathMob(id) || p.report.ElvenPaths && (elvenMob(id) || id == 30426)
}
func pathHTML(file string) (string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	if len(b) == 0 || len(b) > 16384 || !utf8.Valid(b) || len(packet{}.text(string(b)))+9 > 16384 {
		return "", fmt.Errorf("invalid fighter page %s", file)
	}
	return string(b), nil
}

func (p *gamePack) loadPathPages(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts", "quests")
	_, a := os.Stat(filepath.Join(dir, warriorName))
	_, b := os.Stat(filepath.Join(dir, rogueName))
	_, k := os.Stat(filepath.Join(dir, elfKnightName))
	_, sc := os.Stat(filepath.Join(dir, elfScoutName))
	elves := !errors.Is(k, os.ErrNotExist) || !errors.Is(sc, os.ErrNotExist)
	_, pk := os.Stat(filepath.Join(dir, palusName))
	_, as := os.Stat(filepath.Join(dir, assassinName))
	dark := !errors.Is(pk, os.ErrNotExist) || !errors.Is(as, os.ErrNotExist)
	if !dark && !elves && errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	pages := map[string]string{}
	type group struct {
		name    string
		id, max int
		extra   string
	}
	groups := []group{
		{warriorName, 30010, 13, "02b"}, {warriorName, 30253, 5, "03b"}, {rogueName, 30379, 11, "02a"}, {rogueName, 30425, 8, ""},
	}
	if elves {
		groups = append(groups, group{elfKnightName, 30327, 11, "02a"}, group{elfKnightName, 30317, 6, ""}, group{elfScoutName, 30328, 8, "02a"}, group{elfScoutName, 30334, 1, ""}, group{elfScoutName, 30337, 9, ""}, group{elfScoutName, 30426, 2, "04"})
	}
	if dark {
		groups = append(groups, group{palusName, 30329, 12, "02a"}, group{palusName, 30422, 6, ""}, group{assassinName, 30416, 11, "02a"}, group{assassinName, 30419, 11, ""}, group{assassinName, 30382, 9, ""})
	}
	for _, v := range groups {
		for i := 0; i <= v.max; i++ {
			suffix := fmt.Sprintf("%02d", i)
			if i == 0 {
				suffix = v.extra
				if suffix == "" {
					continue
				}
			}
			name := fmt.Sprintf("%d-%s.htm", v.id, suffix)
			html, err := pathHTML(filepath.Join(dir, v.name, name))
			if err != nil {
				return err
			}
			pages[name] = html
		}
	}
	for from, to := range map[string]string{"30010-01": "30010-05", "30010-05": "30010-06", "30253-01": "30253-02", "30010-09": "30010-11", "30379-01": "30379-05", "30379-05": "30379-06", "30425-01": "30425-02", "30425-02": "30425-05"} {
		script := warriorScript
		if strings.HasPrefix(from, "30379") || strings.HasPrefix(from, "30425") {
			script = rogueScript
		}
		if !strings.Contains(pages[from+".htm"], `"bypass `+script+to+`.htm"`) {
			return fmt.Errorf("missing fighter quest choice on %s", from)
		}
	}
	if elves {
		for from, to := range map[string]string{"30327-01": "30327-05", "30327-05": "30327-06", "30317-01": "30317-02", "30328-01": "30328-05", "30337-01": "30337-02", "30337-02": "30337-03"} {
			script := elfKnightScript
			if strings.HasPrefix(from, "30328") || strings.HasPrefix(from, "30337") {
				script = elfScoutScript
			}
			if !strings.Contains(pages[from+".htm"], `"bypass `+script+to+`.htm"`) {
				return fmt.Errorf("missing elven choice on %s", from)
			}
		}
		p.report.ElvenPaths = true
	}
	if dark {
		for _, edge := range [][3]int32{{30329, 1, 5}, {30329, 5, 6}, {30329, 9, 10}, {30422, 1, 2}, {30422, 5, 6}, {30416, 1, 5}, {30419, 1, 2}, {30419, 2, 4}, {30419, 2, 5}, {30419, 4, 5}, {30382, 1, 2}, {30382, 2, 3}} {
			script := palusScript
			if darkNPC(edge[0]) == 411 {
				script = assassinScript
			}
			from := fmt.Sprintf("%d-%02d.htm", edge[0], edge[1])
			if !strings.Contains(pages[from], fmt.Sprintf(`"bypass %s%d-%02d.htm"`, script, edge[0], edge[2])) {
				return fmt.Errorf("missing dark fighter choice on %s", from)
			}
		}
		p.report.DarkFighters = true
	}
	p.pathPages = pages
	return nil
}

func (p *gamePack) enableFighterPaths(root string) error {
	if p.geo == nil || p.stories["noquest"] == "" || len(p.fighters) == 0 {
		return errors.New("missing fighter progression, terrain or stories")
	}
	steps := []fighterStep{warriorPath, roguePath}
	pages := []int{2, 3, 4, 8, 9, 10, 21, 22, 23, 24, 29, 30, 31, 32}
	if p.report.ElvenPaths {
		steps = append(steps, elfKnightPath, elfScoutPath)
		pages = append(pages, 11, 12, 13, 14, 15, 16, 17, 33, 34, 35, 36, 37, 38, 39, 40)
	}
	if p.report.DarkFighters {
		steps = append(steps, palusPath, assassinPath)
		if err := p.loadDarkMasters(root); err != nil {
			return err
		}
	}
	if p.report.OrcPaths {
		steps = append(steps, raiderPath, monkPath)
		if err := p.enableOrcs(root); err != nil {
			return err
		}
	}
	if p.report.ShamanScavenger {
		steps = append(steps, scavengerPath)
		if err := p.enableShamanScavenger(root); err != nil {
			return err
		}
	}
	if p.report.Artisan {
		steps = append(steps, artisanPath)
		if err := p.enableArtisan(root); err != nil {
			return err
		}
	}
	for _, step := range steps {
		if err := p.loadFighterTree(filepath.Join(root, "data", "stats", "players"), step); err != nil {
			return fmt.Errorf("%s: %w", step.tree, err)
		}
	}
	for _, master := range fighterSteps[0].masters {
		m := p.fighters[master]
		for _, page := range pages {
			name := fmt.Sprintf("%d-%02d.htm", master, page)
			html, err := pathHTML(filepath.Join(root, "data", "scripts", "village_master", m.script, name))
			if err != nil {
				return err
			}
			if class, ok := map[int]int{2: 1, 8: 7, 12: 19, 15: 22}[page]; ok {
				if !strings.Contains(html, fmt.Sprintf("Script %s %d\"", m.script, class)) {
					return fmt.Errorf("missing class choice %s", name)
				}
			}
			m.pages[name] = html
		}
	}
	batch, err := p.itemBatch(root, 1138)
	if err != nil {
		return err
	}
	for _, span := range [][2]int32{{1138, 1145}, {1180, 1190}} {
		for id := span[0]; id <= span[1]; id++ {
			d, e := batch.lookup(root, id)
			if e != nil {
				return e
			}
			if pathWeapon(id) {
				if d.slot != 7 || d.stackable || d.bow != (id == 1181) || d.stats["pAtk"] <= 0 {
					return fmt.Errorf("invalid quest weapon %d", id)
				}
			} else if d.category != 3 || !d.stackable || d.slot != -1 {
				return fmt.Errorf("invalid fighter quest item %d", id)
			}
			d.noSale = true
			p.defs[id] = d
		}
	}
	if p.report.ElvenPaths || p.report.DarkFighters || p.report.OrcPaths {
		for q, ids := range elvenItems {
			if !p.hasFighterPath(q) {
				continue
			}
			for _, id := range ids {
				d, e := p.readItem(root, id)
				if e != nil {
					return e
				}
				if d.category != 3 || !d.stackable || d.slot != -1 {
					return fmt.Errorf("invalid elven quest item %d", id)
				}
				d.noSale = true
				p.defs[id] = d
			}
		}
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			switch {
			case p.report.DarkFighters && (darkNPC(id) != 0 || p.darkMasters[id] != nil):
				if p.darkMasters[id] == nil && !hasBypass(n.data.pages[0], "Script") {
					return fmt.Errorf("missing dark quest menu %d", id)
				}
			case id == 30010 || id == 30253 || id == 30379 || id == 30425 || p.report.ElvenPaths && elvenNPC(id) != 0:
				if !strings.Contains(n.data.pages[0], `"bypass Script"`) {
					return fmt.Errorf("missing fighter quest menu %d", id)
				}
			default:
				if !p.fighterSpawn(id) || !n.monster() {
					continue
				}
			}
			seen[id] = true
		}
	}
	want := 13
	if p.wolf != nil {
		want += 9
	}
	if p.report.Artisan {
		want += 2
	}
	if p.report.ShamanScavenger {
		want += 5
	}
	if p.report.OrcPaths {
		want += 11
	}
	if p.report.DarkMystics {
		want += 9
	}
	if p.report.DarkFighters {
		want += 11
	}
	if p.report.ElvenPaths {
		want += 9
	}
	if len(seen) != want {
		return fmt.Errorf("missing fighter spawns, found %v", seen)
	}
	p.report.FighterPaths = true
	return nil
}
