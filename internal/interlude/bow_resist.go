// Adapted from CT0 DefenceTrait.onStart and Formulas.calcWeaponTraitBonus. See NOTICE.
package interlude

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

type npcSkillRef struct {
	ID    int32  `xml:"id,attr"`
	Level string `xml:"level,attr"`
}

// Keep the delta from the neutral trait (1) so the zero value is neutral
// and a -100% vulnerability can still produce a zero defence trait.
type bowResistance float64

func (r bowResistance) multiplier() float64 {
	bonus := 1 - float64(r)
	if bonus == 0 {
		return 0
	}
	return min(2, max(0.05, bonus))
}

// Only passive DefenceTrait.BOW entries in ordinary CT0 monster skill lists.
// The pack contains at most two distinct such skills on any one monster.
type bowResistanceTable map[int32][]float32

func (r *bowResistanceTable) apply(dir string, d *npcData) error {
	if d.Type != "Monster" {
		return nil
	}
	var ranks [4]int
	ids := [...]int32{4071, 4276, 4416, 4444}
	for _, ref := range d.SkillList {
		for i, id := range ids {
			if ref.ID != id {
				continue
			}
			rank, err := strconv.Atoi(ref.Level)
			if err != nil || rank < 1 || rank > bowRanks(id) {
				return fmt.Errorf("invalid %d rank %q", id, ref.Level)
			}
			// NpcData stores skills by ID. The last occurrence replaces earlier ranks.
			ranks[i] = rank
		}
	}
	defence := float32(1)
	for i, rank := range ranks {
		if rank == 0 {
			continue
		}
		id := ids[i]
		table := (*r)[id]
		if table == nil {
			lo := id / 100 * 100
			path := filepath.Join(dir, "stats", "skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
			var err error
			table, err = readBowResistance(path, id)
			if err != nil {
				return err
			}
			if *r == nil {
				*r = make(bowResistanceTable)
			}
			(*r)[id] = table
		}
		// DefenceTrait.onStart multiplies floats. Values >= 2 only increment
		// traitsInvul, which calcWeaponTraitBonus does not consult.
		if factor := table[rank-1]; factor < 2 {
			defence *= factor
		}
	}
	d.bowDefence = bowResistance(float64(defence) - 1)
	return nil
}

func bowRanks(id int32) int {
	if id == 4416 {
		return 24
	}
	return 5
}

func readBowResistance(path string, id int32) ([]float32, error) {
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
	if err := readDataXML(path, &batch); err != nil {
		return nil, err
	}
	name := "#traits"
	if id == 4416 {
		name = "#pDefBows"
	}
	var values []string
	for _, s := range batch.Skills {
		if s.ID != id {
			continue
		}
		if values != nil || s.Levels != strconv.Itoa(bowRanks(id)) || s.Mode != "P" || s.Target != "SELF" || len(s.Effects) != 1 || s.Effects[0].Name != "DefenceTrait" || s.Effects[0].Bow != name {
			return nil, fmt.Errorf("unsupported %d definition in %s", id, path)
		}
		for _, table := range s.Tables {
			if table.Name != name {
				continue
			}
			if values != nil {
				return nil, fmt.Errorf("duplicate %d table in %s", id, path)
			}
			values = strings.Fields(table.Values)
		}
		if len(values) != bowRanks(id) {
			return nil, fmt.Errorf("invalid %d table in %s", id, path)
		}
	}
	if values == nil {
		return nil, fmt.Errorf("missing %d in %s", id, path)
	}
	result := make([]float32, len(values))
	for i, raw := range values {
		pct, err := strconv.ParseFloat(raw, 32)
		if err != nil || math.IsNaN(pct) || pct < -100 || pct > 100 {
			return nil, fmt.Errorf("invalid %d resistance %q", id, raw)
		}
		result[i] = (float32(pct) + 100) / 100
	}
	return result, nil
}
