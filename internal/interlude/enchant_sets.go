// CT0 ArmorSet.isEnchanted6 and the enchant6skill entries in the shared pack.
package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

type setBonus struct {
	pieces                 [5]int32
	physical, magic, evade int32
	regen, load            float64
}
type setPart struct {
	ID int32 `xml:"id,attr"`
}

func (p *gamePack) loadEnchantSets(root string) error {
	// Limit parsing to the 15 passive set skills, other effects use table references.
	var raw struct {
		Skills []struct {
			ID   int32 `xml:"id,attr"`
			Adds []struct {
				Stat  string `xml:"stat,attr"`
				Value string `xml:"value"`
			} `xml:"effects>effect>add"`
			Muls []struct {
				Stat  string `xml:"stat,attr"`
				Value string `xml:",chardata"`
			} `xml:"effects>effect>mul"`
		} `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data/stats/skills/03600-03699.xml"), &raw); err != nil {
		return err
	}
	effects := map[int32]setBonus{}
	for _, skill := range raw.Skills {
		if skill.ID < 3611 || skill.ID > 3625 {
			continue
		}
		var bonus setBonus
		for _, a := range skill.Adds {
			v, err := strconv.ParseFloat(strings.TrimSpace(a.Value), 64)
			if err != nil {
				return err
			}
			switch a.Stat {
			case "pDef":
				bonus.physical = int32(v)
			case "mDef":
				bonus.magic = int32(v)
			case "rEvas":
				bonus.evade = int32(v)
			case "regMp":
				bonus.regen = v
			default:
				return fmt.Errorf("invalid armor set bonus %s", a.Stat)
			}
		}
		for _, m := range skill.Muls {
			if m.Stat != "weightLimit" {
				return fmt.Errorf("unexpected set multiplier %s", m.Stat)
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(m.Value), 64)
			if err != nil {
				return err
			}
			bonus.load = v
		}
		effects[skill.ID] = bonus
	}
	count := 0
	for _, file := range []string{"d_grade", "c_grade", "b_grade", "a_grade", "s_grade", "clan"} {
		var list struct {
			Sets []struct {
				Chest  setPart `xml:"chest"`
				Legs   setPart `xml:"legs"`
				Head   setPart `xml:"head"`
				Gloves setPart `xml:"gloves"`
				Feet   setPart `xml:"feet"`
				Skill  setPart `xml:"enchant6skill"`
			} `xml:"set"`
		}
		if err := p.fishingFile(root, "stats/armorsets/"+file+".xml", &list); err != nil {
			return err
		}
		for _, set := range list.Sets {
			if set.Skill.ID == 0 {
				continue
			}
			bonus, ok := effects[set.Skill.ID]
			chest := p.defs[set.Chest.ID].enchant
			if !ok || chest == nil || chest.set != nil {
				return fmt.Errorf("invalid set %d", set.Chest.ID)
			}
			bonus.pieces = [5]int32{set.Chest.ID, set.Legs.ID, set.Head.ID, set.Gloves.ID, set.Feet.ID}
			for _, id := range bonus.pieces {
				if id != 0 && p.defs[id].enchant == nil {
					return fmt.Errorf("unknown enchanted set member %d", id)
				}
			}
			chest.set = &bonus
			count++
		}
	}
	if count != 49 {
		return fmt.Errorf("expected 49 enchantable armor sets, got %d", count)
	}
	return nil
}

func (b bag) armorBonus() *setBonus {
	var set *setBonus
	var slots [13]int32
	for i := range b {
		item := &b[i]
		if item.EnchantLevel >= 6 && item.EquippedSlot >= 6 && item.EquippedSlot <= 12 {
			slots[item.EquippedSlot] = item.ItemID
			if item.EquippedSlot == 10 && item.def.enchant != nil {
				set = item.def.enchant.set
			}
		}
	}
	if set != nil {
		for i, slot := range [...]int{10, 11, 6, 9, 12} {
			if id := set.pieces[i]; id != 0 && slots[slot] != id {
				return nil
			}
		}
	}
	return set
}
