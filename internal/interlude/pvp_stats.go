// CT0 Formulas and the passive Buff effects referenced by equipped weapons.
package interlude

import (
	"fmt"
	"l2solo/internal/gamedata"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

type pvpKind int

const (
	pvpAttack pvpKind = iota
	pvpPhysical
	pvpMagic
)

type pvpRates [3]float64
type weaponPvP struct{ normal, plusFour pvpRates }
type pvpSkill struct {
	ID     int32  `xml:"id,attr"`
	Mode   string `xml:"operateType"`
	Tables []struct {
		Name string `xml:"name,attr"`
		Text string `xml:",chardata"`
	} `xml:"table"`
	Effects []struct {
		Name string `xml:"name,attr"`
		Add  []struct {
			Stat string `xml:"stat,attr"`
			Text string `xml:",chardata"`
		} `xml:"add"`
		Mul []struct {
			Stat string `xml:"stat,attr"`
			Text string `xml:",chardata"`
		} `xml:"mul"`
	} `xml:"effects>effect"`
}

func loadPvPSkills(root string) (map[int32]pvpSkill, error) {
	skills := map[int32]pvpSkill{}
	for _, name := range []string{"03000-03099", "03500-03599", "03600-03699"} {
		var doc struct {
			Skills []pvpSkill `xml:"skill"`
		}
		if err := readDataXML(filepath.Join(root, "data/stats/skills", name+".xml"), &doc); err != nil {
			return nil, err
		}
		for _, row := range doc.Skills {
			if row.ID == 3599 && (row.Mode != "P" || len(row.Effects) != 1 || row.Effects[0].Name != "Buff" || len(row.Effects[0].Add) != 1 || row.Effects[0].Add[0].Stat != "atkCountMax" || strings.TrimSpace(row.Effects[0].Add[0].Text) != "4") {
				return nil, fmt.Errorf("unexpected polearm multi-attack")
			}
			if row.Mode == "P" {
				skills[row.ID] = row
			}
		}
	}
	return skills, nil
}
func (skill pvpSkill) factor(raw string, level int32) (float64, error) {
	v := strings.TrimSpace(raw)
	if strings.HasPrefix(v, "#") {
		for _, table := range skill.Tables {
			if table.Name == v {
				fields := strings.Fields(table.Text)
				if level > 0 && int(level) <= len(fields) {
					v = fields[level-1]
				}
				break
			}
		}
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("invalid PvP factor skill %d rank %d: %s", skill.ID, level, v)
	}
	return f, nil
}
func (p *gamePack) bindPvP(root string, batch itemBatch, item gamedata.Item, skills map[int32]pvpSkill) error {
	var bonus weaponPvP
	found := false
	for _, ref := range item.Skills {
		values := &bonus.normal
		switch ref.Type {
		case "":
		case "ON_ENCHANT_4":
			values = &bonus.plusFour
		default:
			continue
		}
		skill := skills[ref.ID]
		for _, e := range skill.Effects {
			if e.Name != "Buff" {
				continue
			}
			for _, mul := range e.Mul {
				var k pvpKind
				switch mul.Stat {
				case "pvpPhysDmg":
					k = pvpAttack
				case "pvpPhysSkillsDmg":
					k = pvpPhysical
				case "pvpMagicalDmg":
					k = pvpMagic
				default:
					continue
				}
				f, err := skill.factor(mul.Text, ref.Level)
				if err != nil {
					return err
				}
				if f == 1 {
					continue
				}
				if values[k] == 0 {
					values[k] = 1
				}
				values[k] *= f
				found = true
			}
		}
	}
	if !found {
		return nil
	}
	d, ok := p.defs[item.ID]
	if !ok {
		var err error
		d, err = batch.lookup(root, item.ID)
		if err != nil {
			return err
		}
	}
	d.pvp = &bonus
	p.defs[item.ID] = d
	return nil
}
func (b bag) pvpFactor(k pvpKind) float64 {
	for i := range b {
		v := &b[i]
		if v.EquippedSlot != 7 || v.def.pvp == nil {
			continue
		}
		f := v.def.pvp.normal[k]
		if f == 0 {
			f = 1
		}
		// Inventory's passive skill checks use the real level, not FuncEnchant's capped level.
		if v.EnchantLevel >= 4 && v.def.pvp.plusFour[k] != 0 {
			f *= v.def.pvp.plusFour[k]
		}
		return f
	}
	return 1
}
