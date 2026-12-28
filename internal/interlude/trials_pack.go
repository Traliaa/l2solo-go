package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var trustNPC = map[int32]int{30191: 9, 30154: 6, 30358: 5, 30464: 3, 30657: 5, 30565: 5, 30515: 5, 30531: 5, 30621: 5, 30031: 1}
var healerNPC = map[int32]int{30473: 9, 30327: 4, 30424: 2, 30428: 4, 30658: 7, 30659: 5, 30660: 4, 30661: 4, 30662: 3, 30663: 3, 30664: 3, 30665: 4, 30674: 4}
var trustMobs = []int32{20013, 20019, 20036, 20044, 20550, 20082, 20084, 20086, 20087, 20088, 20157, 20230, 20232, 20234, 20553, 20213}

func trialField(id int32) bool {
	if id == 30621 || id == 30660 {
		return true
	}
	for _, v := range trustMobs {
		if id == v {
			return true
		}
	}
	return false
}
func loadTrials(dir string) (map[string]string, error) {
	pages := map[string]string{}
	files := []string{"30464.html", "30473.html", "30191-01a.htm", "30191-04a.htm", "30473-04a.htm", "30674-02a.htm"}
	for _, group := range []map[int32]int{trustNPC, healerNPC} {
		for id, count := range group {
			if id != 30464 && id != 30473 {
				files = append(files, fmt.Sprintf("%d.htm", id))
			}
			for i := 1; i <= count; i++ {
				files = append(files, fmt.Sprintf("%d-%02d.htm", id, i))
			}
		}
	}
	for _, name := range files {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		if len(b) == 0 || len(b) > 16384 || !utf8.Valid(b) || len(packet{}.text(string(b)))+9 > 16384 {
			return nil, fmt.Errorf("invalid trial page %s", name)
		}
		pages[name] = string(b)
	}
	return pages, nil
}
func (p *gamePack) checkTrials(root string) error {
	if p.duty == nil {
		return fmt.Errorf("paladin trials require duty pack")
	}
	for id := int32(2734); id <= 2820; id++ {
		if id > 2761 && id < 2810 {
			continue
		}
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		if d.category != 3 || !d.noSale {
			return fmt.Errorf("invalid trial item %d", id)
		}
		p.defs[id] = d
	}
	dir := filepath.Join(root, "data")
	rows, err := readXMLNPCBatch(filepath.Join(dir, "stats/npcs/27100-27199.xml"))
	if err != nil {
		return err
	}
	var resist bowResistanceTable
	for _, id := range []int32{27120, 27121, 27123, 27124, 27125, 27126, 27127, 27134} {
		for _, d := range rows {
			if d.ID != id {
				continue
			}
			if d.Type != "Monster" || !d.validMonster() {
				return fmt.Errorf("invalid trial monster %d", id)
			}
			d.armed, err = p.monsterArmed(root, d.Equipment.RightHand)
			if err != nil {
				return err
			}
			if err = resist.apply(dir, d); err != nil {
				return err
			}
			p.duty.spirits[id] = d
		}
		if p.duty.spirits[id] == nil {
			return fmt.Errorf("missing trial monster %d", id)
		}
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			seen[id] = true
			if trustNPC[id]+healerNPC[id] == 0 {
				continue
			}
			if n.data.pages == nil {
				n.data.pages = map[int]string{}
			}
			if !strings.Contains(n.data.pages[0], `"bypass Script"`) {
				n.data.pages[0] = p.trials[fmt.Sprintf("%d.htm", id)]
			}
			if page := p.trials[fmt.Sprintf("%d.html", id)]; page != "" {
				n.data.pages[0] = page
			}
			if !strings.Contains(n.data.pages[0], `"bypass Script"`) {
				return fmt.Errorf("missing trial menu %d %s", id, n.data.Type)
			}
		}
	}
	for _, group := range []map[int32]int{trustNPC, healerNPC} {
		for id := range group {
			if !seen[id] {
				return fmt.Errorf("missing trial NPC %d", id)
			}
		}
	}
	for _, id := range trustMobs {
		if !seen[id] {
			return fmt.Errorf("missing trial monster %d", id)
		}
	}
	p.report.PaladinTrials = p.report.DutyQuest && os.Getenv("CT0_PALADIN_PAUSED") != "1"
	return nil
}
func trialSummon(id int32) bool {
	return id == 27120 || id == 27121 || id >= 27123 && id <= 27127 || id == 27134
}
