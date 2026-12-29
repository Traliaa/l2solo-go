// Adapted from CT0 EnchantItemGroupsData, EnchantItemData and Player.ini. See NOTICE.
package interlude

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"l2solo/internal/gamedata"
)

type enchantScroll struct {
	ID              int32   `xml:"id,attr"`
	Grade           string  `xml:"targetGrade,attr"`
	Max             int32   `xml:"maxEnchant,attr"`
	Bonus           float64 `xml:"bonusRate,attr"`
	weapon, blessed bool
}
type enchantRates [17]float64
type enchantGear struct {
	name     string
	set      *setBonus
	rates    *enchantRates
	crystals int32
	skill    int32
	power    float64
}
type crystalGrade struct{ id, armor, weapon, one, two, bow, magic int32 }

var crystalGrades = map[string]crystalGrade{
	"D": {1458, 11, 90, 2, 2, 4, 2},
	"C": {1459, 6, 45, 3, 4, 6, 3},
	"B": {1460, 11, 67, 3, 4, 6, 3},
	"A": {1461, 20, 145, 4, 5, 8, 3},
	"S": {1462, 25, 250, 5, 6, 10, 4},
}

func (p *gamePack) enchantGroups(root string) (map[string]*enchantRates, error) {
	var doc struct {
		Rates []struct {
			Name    string `xml:"name,attr"`
			Current []struct {
				Range  string  `xml:"enchant,attr"`
				Chance float64 `xml:"chance,attr"`
			} `xml:"current"`
		} `xml:"enchantRateGroup"`
		Bindings []struct {
			Group string `xml:"group,attr"`
			Items []struct {
				Slot  string `xml:"slot,attr"`
				Magic bool   `xml:"magicWeapon,attr"`
			} `xml:"item"`
		} `xml:"enchantScrollGroup>enchantRate"`
	}
	if err := p.fishingFile(root, "EnchantItemGroups.xml", &doc); err != nil {
		return nil, err
	}
	rates := map[string]*enchantRates{}
	for _, r := range doc.Rates {
		table := new(enchantRates)
		next := 0
		for _, row := range r.Current {
			var a, b int
			if _, e := fmt.Sscanf(row.Range, "%d-%d", &a, &b); e != nil || a != next || b < a || b > 65535 || !(row.Chance >= 0 && row.Chance <= 100) {
				return nil, fmt.Errorf("invalid enchant range %s", row.Range)
			}
			for j := a; j <= min(b, 16); j++ {
				table[j] = row.Chance
			}
			next = b + 1
		}
		if next < 17 || table[16] != 0 || rates[r.Name] != nil {
			return nil, fmt.Errorf("invalid enchant table %s", r.Name)
		}
		rates[r.Name] = table
	}
	groups := map[string]*enchantRates{}
	for _, r := range doc.Bindings {
		for _, item := range r.Items {
			key := item.Slot
			if item.Magic {
				key += "/magic"
			}
			if rates[r.Group] == nil || groups[key] != nil {
				return nil, fmt.Errorf("invalid enchant group %s", key)
			}
			groups[key] = rates[r.Group]
		}
	}
	if len(groups) != 15 {
		return nil, fmt.Errorf("incomplete enchant bindings %d", len(groups))
	}
	// All CT0 armor HP entries are zero. Never silently ignore a changed pack.
	var hp struct {
		Rows []struct {
			Values []int `xml:"bonus"`
		} `xml:"enchantHP"`
	}
	if err := p.fishingFile(root, "stats/enchantHPBonus.xml", &hp); err != nil {
		return nil, err
	}
	if len(hp.Rows) != 6 {
		return nil, fmt.Errorf("incomplete enchant HP data")
	}
	for _, row := range hp.Rows {
		for _, v := range row.Values {
			if v != 0 {
				return nil, fmt.Errorf("unexpected CT0 HP bonus %d", v)
			}
		}
	}
	return groups, nil
}

func (p *gamePack) loadEnchants(root string) error {
	groups, err := p.enchantGroups(root)
	if err != nil {
		return err
	}
	var list struct {
		Rows []enchantScroll `xml:"enchant"`
	}
	if err = p.fishingFile(root, "EnchantItemData.xml", &list); err != nil {
		return err
	}
	p.enchants = map[int32]enchantScroll{}
	for _, sc := range list.Rows {
		d, e := p.readItem(root, sc.ID)
		if e != nil {
			return e
		}
		switch d.etcType {
		case "SCRL_ENCHANT_WP", "BLESS_SCRL_ENCHANT_WP":
			sc.weapon = true
		case "SCRL_ENCHANT_AM", "BLESS_SCRL_ENCHANT_AM":
		default:
			return fmt.Errorf("unknown scroll type %d", sc.ID)
		}
		sc.blessed = strings.HasPrefix(d.etcType, "BLESS_")
		if sc.Max == 0 {
			sc.Max = 65535
		}
		if d.handler != "EnchantScrolls" || crystalGrades[sc.Grade].id == 0 || p.enchants[sc.ID].ID != 0 || !(sc.Bonus >= 0 && sc.Bonus <= 100) {
			return fmt.Errorf("invalid scroll %d", sc.ID)
		}
		p.enchants[sc.ID] = sc
		p.defs[sc.ID] = d
	}
	if len(p.enchants) != 30 {
		return fmt.Errorf("expected 30 CT0 scrolls")
	}
	for _, grade := range crystalGrades {
		d, e := p.readItem(root, grade.id)
		if e != nil {
			return e
		}
		if !d.stackable {
			return fmt.Errorf("invalid crystal %d", grade.id)
		}
		p.defs[grade.id] = d
	}
	tables := map[int32][]string{}
	for id, name := range map[int32]string{3042: "#cAtkAdd", 3044: "#critRate", 3045: "#pAtkSpd", 3046: "#accCombat"} {
		skill, e := readBowSkill(filepath.Join(root, "data/stats/skills/03000-03099.xml"), id)
		if e != nil {
			return e
		}
		tables[id], e = skill.table(name, 20)
		if e != nil {
			return e
		}
	}
	skills, err := loadPvPSkills(root)
	if err != nil {
		return err
	}
	for start := int32(1); start <= gamedata.Count; start += 100 {
		batch, e := p.itemBatch(root, start)
		if e != nil {
			return e
		}
		for _, item := range batch.Items {
			if item.Type != "Armor" && item.Type != "Weapon" {
				continue
			}
			if err = p.bindEnchant(root, batch, item, groups, tables); err != nil {
				return err
			}
			if item.Type == "Weapon" {
				if err = p.bindPvP(root, batch, item, skills); err != nil {
					return err
				}
			}
		}
	}
	return p.loadEnchantSets(root)
}

func (p *gamePack) bindEnchant(root string, batch itemBatch, item gamedata.Item, groups map[string]*enchantRates, tables map[int32][]string) error {
	id := item.ID
	if id >= 7816 && id <= 7831 || id == 13293 || id == 13294 || id == 13296 {
		return nil
	}
	var enabled, magic bool
	var slot, grade string
	gear := enchantGear{name: item.Name}
	for _, v := range item.Sets {
		switch v.Key {
		case "enchant_enabled":
			enabled = v.Value == "true"
		case "is_magic_weapon":
			magic = v.Value == "true"
		case "bodypart":
			slot = v.Value
		case "crystal_type":
			grade = v.Value
		case "crystal_count":
			n, e := strconv.ParseInt(v.Value, 10, 32)
			if e != nil || n < 0 || n > math.MaxInt32/2 {
				return fmt.Errorf("invalid crystals %d", id)
			}
			gear.crystals = int32(n)
		}
	}
	if !enabled || grade == "" || slot == "back" {
		return nil
	}
	if slot == "onepiece" {
		slot = "fullarmor"
	}
	if slot == "underwear" {
		slot = "shirt"
	}
	if magic {
		slot += "/magic"
	}
	gear.rates = groups[slot]
	if gear.rates == nil || crystalGrades[grade].id == 0 {
		return fmt.Errorf("invalid enchant target %d %s %s", id, slot, grade)
	}
	d, ok := p.defs[id]
	if !ok {
		var e error
		d, e = batch.lookup(root, id)
		if e != nil {
			return fmt.Errorf("gear %d: %w", id, e)
		}
	}
	for _, skill := range item.Skills {
		if skill.Type != "ON_ENCHANT_4" {
			continue
		}
		gear.skill = skill.ID
		if gear.skill == 3013 || gear.skill == 3570 {
			continue
		}
		values := tables[skill.ID]
		if skill.Level < 1 || int(skill.Level) > len(values) {
			return fmt.Errorf("invalid enchant skill %d", id)
		}
		value, e := strconv.ParseFloat(values[skill.Level-1], 64)
		if e != nil {
			return e
		}
		gear.power = value
	}
	d.enchant = &gear
	p.defs[id] = d
	return nil
}
