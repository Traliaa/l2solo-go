// Adapted from CT0 DefenceTrait.onStart and Formulas.calcWeaponTraitBonus. See NOTICE.
package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

type npcSkillRef struct {
	ID    int32  `xml:"id,attr"`
	Level string `xml:"level,attr"`
}

// Only the passive Resist Bow Weapons. Cache its five ranks per pack, not per hit.
type bowResistanceTable [5]float32

func (r *bowResistanceTable) apply(dir string, d *npcData) error {
	if d.Type != "Monster" {
		return nil
	}
	rank := 0
	for _, ref := range d.SkillList {
		if ref.ID != 4071 {
			continue
		}
		v, err := strconv.Atoi(ref.Level)
		if err != nil || v < 1 || v > len(r) || rank != 0 {
			return fmt.Errorf("invalid or duplicate 4071 rank %q", ref.Level)
		}
		rank = v
	}
	if rank == 0 {
		return nil
	}
	if r[0] == 0 {
		table, err := readBowResistance(filepath.Join(dir, "stats", "skills", "04000-04099.xml"))
		if err != nil {
			return err
		}
		*r = table
	}
	d.bowDefence = r[rank-1]
	return nil
}

func readBowResistance(path string) (bowResistanceTable, error) {
	var batch struct {
		Skills []struct {
			ID      int32  `xml:"id,attr"`
			Levels  string `xml:"levels,attr"`
			Mode    string `xml:"operateType"`
			Target  string `xml:"targetType"`
			Effects []struct {
				Name string `xml:"name,attr"`
				Bow  string `xml:"BOW"`
			} `xml:"effects>effect"`
			Tables []struct {
				Name   string `xml:"name,attr"`
				Values string `xml:",chardata"`
			} `xml:"table"`
		} `xml:"skill"`
	}
	var result bowResistanceTable
	if err := readDataXML(path, &batch); err != nil {
		return result, err
	}
	var values []string
	for _, s := range batch.Skills {
		if s.ID != 4071 {
			continue
		}
		if values != nil || s.Levels != "5" || s.Mode != "P" || s.Target != "SELF" || len(s.Effects) != 1 || s.Effects[0].Name != "DefenceTrait" || s.Effects[0].Bow != "#traits" {
			return result, fmt.Errorf("unsupported 4071 definition in %s", path)
		}
		for _, table := range s.Tables {
			if table.Name == "#traits" {
				if values != nil {
					return result, fmt.Errorf("duplicate 4071 table in %s", path)
				}
				values = strings.Fields(table.Values)
			}
		}
		if len(values) != len(result) {
			return result, fmt.Errorf("invalid 4071 table in %s", path)
		}
	}
	if values == nil {
		return result, fmt.Errorf("missing 4071 in %s", path)
	}
	for i, raw := range values {
		pct, err := strconv.ParseFloat(raw, 32)
		// This passive only has positive resistance and never hits the trait clamp.
		if err != nil || !(pct > 0 && pct <= 95) {
			return bowResistanceTable{}, fmt.Errorf("invalid 4071 resistance %q", raw)
		}
		result[i] = (float32(pct) + 100) / 100
	}
	return result, nil
}
