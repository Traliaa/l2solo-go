// Adapted from CT0 AttackTrait, DefenceTrait and Formulas.calcAttackTraitBonus. See NOTICE.
package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"time"
)

type weaknessFields struct {
	Bug       string `xml:"BUG_WEAKNESS"`
	Giant     string `xml:"GIANT_WEAKNESS"`
	Construct string `xml:"CONSTRUCT_WEAKNESS"`
	Animal    string `xml:"ANIMAL_WEAKNESS"`
	Plant     string `xml:"PLANT_WEAKNESS"`
	Beast     string `xml:"BEAST_WEAKNESS"`
	Dragon    string `xml:"DRAGON_WEAKNESS"`
}

// In passive ID order 4058..4061. The first two names disagree with their XML fields.
func (f weaknessFields) values() [7]string {
	return [7]string{f.Animal, f.Plant, f.Beast, f.Dragon, f.Bug, f.Giant, f.Construct}
}

var weaknessTraits = map[int32][]int{
	87: {0}, 104: {1}, 80: {2}, 88: {3}, 75: {4},
	359: {4, 0, 1}, 360: {2, 3, 5, 6},
}

func detectWeakness(id int32) bool { return len(weaknessTraits[id]) > 0 }

type weaknessTable struct {
	passive [7]float32
	ranks   [24][7]float32
}

func loadWeakness(root string) (*weaknessTable, error) {
	table := new(weaknessTable)
	dir := filepath.Join(root, "data", "stats", "skills")
	all, err := readBowSkill(filepath.Join(dir, "04400-04499.xml"), 4416)
	if err != nil {
		return nil, err
	}
	if all.Mode != "P" || all.Target != "SELF" || all.Levels != "24" || len(all.Effects) != 1 || all.Effects[0].Name != "DefenceTrait" {
		return nil, fmt.Errorf("invalid weakness skill 4416")
	}
	for i, name := range all.Effects[0].values() {
		rows, err := all.table(name, 24)
		if err != nil {
			return nil, err
		}
		for j, row := range rows {
			factor, err := bowFactor(row)
			if err != nil || factor <= 1 || factor >= 2 {
				return nil, fmt.Errorf("invalid weakness 4416/%d: %q", j+1, row)
			}
			table.ranks[j][i] = factor
		}
		if i > 4 {
			continue
		}
		id := int32(4058 + i)
		if i == 4 {
			id = 4057
		}
		d, err := readBowSkill(filepath.Join(dir, "04000-04099.xml"), id)
		if err != nil {
			return nil, err
		}
		if d.Mode != "P" || d.Target != "SELF" || d.Levels != "1" || len(d.Effects) != 1 || d.Effects[0].Name != "DefenceTrait" || d.Effects[0].values()[i] != "-15" {
			return nil, fmt.Errorf("invalid weakness skill %d", id)
		}
		table.passive[i] = 0.85
	}
	return table, nil
}

func (s *play) attackTraits(now time.Time, d *npcData, weapon float64) float64 {
	if len(s.boosts) == 0 || weapon == 0 || s.game.weakness == nil {
		return weapon
	}
	for _, id := range [...]int32{87, 104, 80, 88, 75, 359, 360} {
		h, ok := s.boosts[id]
		if !ok || !now.Before(h.until) {
			continue
		}
		var rank int
		var weak [7]bool
		for _, ref := range d.SkillList {
			if ref.ID == 4416 {
				rank, _ = strconv.Atoi(ref.Level)
			}
			if ref.ID == 4057 {
				weak[4] = ref.Level == "1"
			} else if ref.ID >= 4058 && ref.ID <= 4061 {
				weak[ref.ID-4058] = ref.Level == "1"
			}
		}
		bonus := 1.0
		for _, i := range weaknessTraits[id] {
			defence := float32(1)
			if rank > 0 && rank <= len(s.game.weakness.ranks) {
				defence = s.game.weakness.ranks[rank-1][i]
			} else if !weak[i] {
				continue
			}
			if weak[i] {
				defence *= s.game.weakness.passive[i]
			}
			bonus *= min(2, max(.05, float64(float32(h.amount)-defence)+1))
		}
		return min(2, max(.05, weapon*bonus))
	}
	return weapon
}
