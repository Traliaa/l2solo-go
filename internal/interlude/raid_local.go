//go:build localdev

package interlude

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
)

// Read only a numeric tuple. No SQL is executed. Deliberately opt-in, one
// ordinary CT0 encounter per local test world, no external raid state.
func (p *gamePack) loadLocalRaid(root string, read npcBatchReader) error {
	file := os.Getenv("CT0_LOCAL_RAID_SQL")
	if file == "" {
		return nil
	}
	id := os.Getenv("CT0_LOCAL_RAID_ID")
	if id != "25038" && id != "25013" && id != "25001" {
		return fmt.Errorf("unsupported CT0_LOCAL_RAID_ID")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var row raidSpawn
	for input := range strings.Lines(string(raw)) {
		line := strings.TrimSpace(input)
		if !strings.HasPrefix(line, "("+id+",") {
			continue
		}
		if row.id != 0 {
			return fmt.Errorf("duplicate raid %s", id)
		}
		if _, err := fmt.Sscanf(line, "(%d,%d,%d,%d,%d,%d,%d,%d,%d)", &row.id, &row.x, &row.y, &row.z, &row.heading, &row.delay, &row.jitter, &row.hp, &row.mp); err != nil {
			return err
		}
	}
	if row.id == 0 {
		return fmt.Errorf("missing raid %s", id)
	}
	if _, ok := p.geo.nearest(point{row.x, row.y, row.z}); !ok {
		return fmt.Errorf("missing raid geodata %s", id)
	}
	dir := filepath.Join(root, "data")
	rows, err := read(filepath.Join(dir, "stats/npcs/25000-25099.xml"))
	if err != nil {
		return err
	}
	defs := map[int32]*npcData{}
	var resist bowResistanceTable
	for _, d := range rows {
		if d.ID < row.id || d.ID > row.id+2 {
			continue
		}
		if !d.validateCombat(d.ID != row.id) || len(d.Spoil) != 0 {
			return fmt.Errorf("unsupported raid stats %d", d.ID)
		}
		if err := resist.apply(dir, d); err != nil {
			return err
		}
		d.armed, err = p.monsterArmed(root, d.Equipment.RightHand)
		if err != nil {
			return err
		}
		for _, g := range d.Groups {
			for _, item := range g.Items {
				if _, ok := p.defs[item.ID]; ok {
					continue
				}
				def, err := p.readItem(root, item.ID)
				if err != nil {
					return fmt.Errorf("raid item %d: %w", item.ID, err)
				}
				p.defs[item.ID] = def
			}
		}
		defs[d.ID] = d
	}
	_, err = p.addRaid(row, defs, rand.Int32N)
	return err
}
