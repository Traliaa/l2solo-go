package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	raiderName   = "Q00414_PathOfTheOrcRaider"
	monkName     = "Q00415_PathOfTheOrcMonk"
	raiderScript = "Script " + raiderName + " "
	monkScript   = "Script " + monkName + " "
	orcScript    = "Script OrcChange1"
)

var (
	raiderPath = fighterStep{parent: 44, class: 45, level: 20, coupon: 8869, tree: "1stClass/OrcRaider.xml", proofs: []int32{1592}, low: 11}
	monkPath   = fighterStep{parent: 44, class: 47, level: 20, coupon: 8869, tree: "1stClass/OrcMonk.xml", proofs: []int32{1615}, low: 15}
)

func orcFixed(id int32) bool {
	switch id {
	case 20320, 27054, 27320, 20014, 20017, 20024, 20415, 20476, 20478, 20479, 21118:
		return true
	}
	return false
}
func (p *gamePack) loadOrcPages(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts", "quests")
	_, a := os.Stat(filepath.Join(dir, raiderName))
	_, b := os.Stat(filepath.Join(dir, monkName))
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	if p.pathPages == nil {
		return errors.New("missing fighter pack for orc quests")
	}
	p.orcPages = map[int32]map[string]string{414: {}, 415: {}}
	for _, v := range []struct {
		q       int32
		id, max int
		extra   []string
	}{
		{414, 30570, 8, []string{"02a", "07a", "07b"}}, {414, 30501, 3, nil}, {414, 31978, 5, nil},
		{415, 30587, 11, []string{"02a", "09a", "09b"}}, {415, 30590, 9, nil}, {415, 30501, 4, nil}, {415, 30591, 4, nil}, {415, 32056, 9, nil}, {415, 31979, 4, nil},
	} {
		name := raiderName
		if v.q == 415 {
			name = monkName
		}
		for j := 1; j <= v.max; j++ {
			v.extra = append(v.extra, fmt.Sprintf("%02d", j))
		}
		for _, suffix := range v.extra {
			file := fmt.Sprintf("%d-%s.htm", v.id, suffix)
			html, err := pathHTML(filepath.Join(dir, name, file))
			if err != nil {
				return err
			}
			p.orcPages[v.q][file] = html
		}
	}
	for _, v := range []struct {
		q        int32
		id       int
		from, to string
	}{
		{414, 30570, "01", "05"}, {414, 30570, "07", "07a"}, {414, 30570, "07", "07b"}, {414, 31978, "01", "02"}, {414, 31978, "02", "03"},
		{415, 30587, "01", "05"}, {415, 30587, "05", "06"}, {415, 30587, "09", "09a"}, {415, 30587, "09", "09b"},
		{415, 32056, "01", "02"}, {415, 32056, "02", "03"}, {415, 32056, "07", "08"}, {415, 31979, "01", "02"}, {415, 31979, "02", "03"}, {415, 31979, "02", "04"},
	} {
		script := raiderScript
		if v.q == 415 {
			script = monkScript
		}
		if !hasBypass(p.orcPages[v.q][fmt.Sprintf("%d-%s.htm", v.id, v.from)], fmt.Sprintf("%s%d-%s.htm", script, v.id, v.to)) {
			return fmt.Errorf("missing orc quest link %v", v)
		}
	}
	p.report.OrcPaths = true
	return nil
}
func (p *gamePack) enableOrcs(root string) error {
	dir := filepath.Join(root, "data")
	p.orcMasters = map[int32]map[string]string{}
	for _, id := range []int32{30500, 30505, 30508, 32097} {
		pages := map[string]string{}
		numbers := []int{1, 2, 3, 4, 5, 9, 11, 12, 13, 14, 15, 16, 17, 18, 23}
		if p.report.ShamanScavenger {
			numbers = append(numbers, 6, 7, 8, 19, 20, 21, 22)
		}
		for _, j := range numbers {
			file := fmt.Sprintf("%d-%02d.htm", id, j)
			h, err := pathHTML(filepath.Join(dir, "scripts", "village_master", "OrcChange1", file))
			if err != nil {
				return err
			}
			pages[file] = h
		}
		for page, class := range map[int]int{2: 45, 4: 47} {
			file := fmt.Sprintf("%d-%02d.htm", id, page)
			if !hasBypass(pages[fmt.Sprintf("%d-01.htm", id)], orcScript+" "+file) || !hasBypass(pages[file], fmt.Sprintf("%s %d", orcScript, class)) {
				return fmt.Errorf("missing orc class link %s", file)
			}
		}
		if p.report.ShamanScavenger {
			choice := fmt.Sprintf("%d-07.htm", id)
			if !hasBypass(pages[fmt.Sprintf("%d-06.htm", id)], orcScript+" "+choice) || !hasBypass(pages[choice], orcScript+" 50") {
				return fmt.Errorf("missing shaman menu %d", id)
			}
		}
		p.orcMasters[id] = pages
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			// Shared with quest 404, already loaded from its own spawn tiles.
			if id == 20359 && n.monster() {
				seen[id] = true
				continue
			}
			cmd := "Script"
			if p.orcMasters[id] != nil {
				cmd = orcScript
				if err := n.data.loadPagesFrom(dir, "villagemaster"); err != nil {
					return err
				}
			} else {
				switch id {
				case 30570, 30501, 31978, 31979:
					if err := n.data.loadPagesFrom(dir, "trainer"); err != nil {
						return err
					}
				case 30587, 30590, 30591, 32056:
				default:
					continue
				}
			}
			if !hasBypass(n.data.pages[0], cmd) {
				return fmt.Errorf("missing orc menu %d %s", id, n.data.Type)
			}
			seen[id] = true
		}
	}
	if len(seen) != 13 {
		return fmt.Errorf("missing orc NPCs %v", seen)
	}
	rows, err := readXMLNPCBatch(filepath.Join(dir, "stats", "npcs", "27000-27099.xml"))
	if err != nil {
		return err
	}
	for _, d := range rows {
		if d.ID != 27045 {
			continue
		}
		if d.Type != "Monster" || !d.validMonster() {
			return errors.New("invalid Kuruka")
		}
		d.armed, err = p.monsterArmed(root, d.Equipment.RightHand)
		if err != nil {
			return err
		}
		var resist bowResistanceTable
		if err = resist.apply(dir, d); err != nil {
			return err
		}
		p.kuruka = d
		return nil
	}
	return errors.New("missing Kuruka")
}
