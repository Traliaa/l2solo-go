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

// Passive DefenceTrait.BOW entries on monsters, raid bosses and grand bosses.
// The pack contains at most two distinct such skills on any one monster.
type bowResistanceTable map[int32][]float32

func (r *bowResistanceTable) apply(dir string, d *npcData) error {
	if d.Type != "Monster" && d.Type != "RaidBoss" && d.Type != "GrandBoss" {
		return nil
	}
	ids := [...]int32{4021, 4062, 4071, 4276, 4416, 4444}
	var ranks [len(ids)]int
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
	if id == 4021 || id == 4062 {
		return 1
	}
	if id == 4416 {
		return 24
	}
	return 5
}

type bowSkill struct {
	Abnormal string `xml:"abnormalType"`
	Priority string `xml:"abnormalLevel"`
	Seconds  string `xml:"abnormalTime"`
	ID       int32  `xml:"id,attr"`
	Levels   string `xml:"levels,attr"`
	Mode     string `xml:"operateType"`
	Target   string `xml:"targetType"`
	Effects  []struct {
		Name string `xml:"name,attr"`
		weaknessFields
		Bow string `xml:"BOW"`
	} `xml:"effects>effect"`
	Tables []struct {
		Name   string `xml:"name,attr"`
		Values string `xml:",chardata"`
	} `xml:"table"`
}

func readBowSkill(path string, id int32) (bowSkill, error) {
	var batch struct {
		Skills []bowSkill `xml:"skill"`
	}
	if err := readDataXML(path, &batch); err != nil {
		return bowSkill{}, err
	}
	var found bowSkill
	for _, s := range batch.Skills {
		if s.ID != id {
			continue
		}
		if found.ID != 0 {
			return bowSkill{}, fmt.Errorf("duplicate skill %d in %s", id, path)
		}
		found = s
	}
	if found.ID == 0 {
		return bowSkill{}, fmt.Errorf("missing skill %d in %s", id, path)
	}
	return found, nil
}

func (s bowSkill) table(name string, count int) ([]string, error) {
	var values []string
	for _, t := range s.Tables {
		if t.Name != name {
			continue
		}
		if values != nil {
			return nil, fmt.Errorf("duplicate %d table %s", s.ID, name)
		}
		values = strings.Fields(t.Values)
	}
	if len(values) != count {
		return nil, fmt.Errorf("invalid %d table %s", s.ID, name)
	}
	return values, nil
}

func bowFactor(raw string) (float32, error) {
	pct, err := strconv.ParseFloat(raw, 32)
	if err != nil || math.IsNaN(pct) || pct < -100 || pct > 100 {
		return 0, fmt.Errorf("invalid bow resistance %q", raw)
	}
	return (float32(pct) + 100) / 100, nil
}

func readBowResistance(path string, id int32) ([]float32, error) {
	s, err := readBowSkill(path, id)
	if err != nil {
		return nil, err
	}
	if s.Levels != strconv.Itoa(bowRanks(id)) || s.Mode != "P" || s.Target != "SELF" || len(s.Effects) != 1 || s.Effects[0].Name != "DefenceTrait" {
		return nil, fmt.Errorf("unsupported %d definition in %s", id, path)
	}
	raw := s.Effects[0].Bow
	values := []string{raw}
	if bowRanks(id) > 1 {
		name := "#traits"
		if id == 4416 {
			name = "#pDefBows"
		}
		if raw != name {
			return nil, fmt.Errorf("unsupported %d bow reference %q", id, raw)
		}
		values, err = s.table(name, bowRanks(id))
		if err != nil {
			return nil, err
		}
	}
	result := make([]float32, len(values))
	for i, value := range values {
		result[i], err = bowFactor(value)
		if err != nil {
			return nil, fmt.Errorf("skill %d: %w", id, err)
		}
	}
	return result, nil
}
