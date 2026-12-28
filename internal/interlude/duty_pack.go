package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	q "l2solo/internal/interlude/quest212"
)

type dutyData struct {
	pages   map[string]string
	spirits map[int32]*npcData
}

func dutyHunt(id int32) bool {
	switch id {
	case 20190, 20191, 20200, 20201, 20144, 20577, 20578, 20579, 20580, 20581, 20582, 20270:
		return true
	}
	return false
}
func loadDutyPages(path string) (*dutyData, error) {
	d := &dutyData{pages: map[string]string{}, spirits: map[int32]*npcData{}}
	files := []string{"30109-04a.htm", "30116.html"}
	for id, num := range map[int]int{30109: 5, 30116: 10, 30311: 2, 30653: 4, 30654: 6, 30655: 5, 30656: 1} {
		for i := 1; i <= num; i++ {
			files = append(files, fmt.Sprintf("%d-%02d.htm", id, i))
		}
	}
	for _, name := range files {
		b, err := os.ReadFile(filepath.Join(path, name))
		if err != nil {
			return nil, err
		}
		if len(b) == 0 || len(b) > 16384 || !utf8.Valid(b) || len(packet{}.text(string(b)))+9 > 16384 {
			return nil, fmt.Errorf("invalid page %s", name)
		}
		d.pages[name] = string(b)
	}
	return d, nil
}

func (p *gamePack) checkDuty(root string) error {
	if p.geo == nil || len(p.fighters) == 0 || p.stories["alreadycompleted"] == "" {
		return errors.New("requires fighter progression, terrain and common dialogs")
	}
	for id := int32(2633); id <= 2646; id++ {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		if d.category != 3 || !d.noSale {
			return fmt.Errorf("not a quest item %d", id)
		}
		p.defs[id] = d
	}
	for _, id := range []int32{q.OldSword, q.Diamond} {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		if id == q.OldSword && (d.slot != 7 || !d.noSale) || id == q.Diamond && !d.stackable {
			return fmt.Errorf("bad duty item %d", id)
		}
		p.defs[id] = d
	}
	dir := filepath.Join(root, "data")
	for _, id := range []int32{q.Herod, q.Talianus} {
		lo := id / 100 * 100
		rows, err := readXMLNPCBatch(filepath.Join(dir, "stats", "npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
		if err != nil {
			return err
		}
		for _, d := range rows {
			if d.ID != id {
				continue
			}
			if id == q.Herod {
				if d.Type != "Monster" || !d.validMonster() {
					return errors.New("invalid Herod")
				}
				d.armed, err = p.monsterArmed(root, d.Equipment.RightHand)
				if err != nil {
					return err
				}
				var table bowResistanceTable
				if err = table.apply(dir, d); err != nil {
					return err
				}
			} else {
				if err = d.loadPages(dir); err != nil {
					return err
				}
				if d.Type != "Folk" || !strings.Contains(d.pages[0], `"bypass Script"`) {
					return errors.New("missing spirit dialog")
				}
			}
			p.duty.spirits[id] = d
		}
		if p.duty.spirits[id] == nil {
			return fmt.Errorf("missing spirit %d", id)
		}
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			seen[id] = true
			switch id {
			case q.Dustin:
				n.data.pages[0] = p.duty.pages["30116.html"]
			case q.Hannavalt, q.Aron, q.Kiel, q.Silvershadow, q.Collin:
			default:
				continue
			}
			menu := n.data.pages[0]
			if id == q.Hannavalt {
				menu = p.fighters[id].root
			}
			if !strings.Contains(menu, `"bypass Script"`) {
				return fmt.Errorf("missing quest menu %d", id)
			}
		}
	}
	for _, id := range []int32{q.Hannavalt, q.Dustin, q.Collin, q.Aron, q.Kiel, q.Silvershadow, 20190, 20191, 20200, 20201, 20144, 20577, 20578, 20579, 20580, 20581, 20582, 20270} {
		if !seen[id] {
			return fmt.Errorf("missing spawn %d", id)
		}
	}
	// Pause event handling without dropping the definitions required to
	// reload players carrying the sword, trophies, or loot from these zones.
	p.report.DutyQuest = os.Getenv("CT0_QUEST212_PAUSED") != "1"
	return nil
}
