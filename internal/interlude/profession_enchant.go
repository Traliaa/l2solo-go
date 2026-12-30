package interlude

import (
	"fmt"
	"l2solo/internal/gamedata"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type rankChange struct {
	Name string `xml:"name,attr"`
	Key  string `xml:",chardata"`
}
type rankEffect struct {
	Bow     string `xml:"BOW"`
	Range   string `xml:"range"`
	Players string `xml:"affectPlayers"`
	Ticks   int    `xml:"ticks,attr"`
	Chance  string `xml:"chance"`
	Mul     []struct {
		Stat string `xml:"stat,attr"`
		Raw  string `xml:",chardata"`
	} `xml:"mul"`
	Name     string `xml:"name,attr"`
	Power    string `xml:"power"`
	Critical string `xml:"criticalChance"`
	Ignore   bool   `xml:"ignoreShieldDefence"`
}
type strikeRank struct {
	price  summonSpec
	attack attackSkill
}
type rankPrice struct {
	ID       int32 `xml:"id,attr"`
	Rank     int32 `xml:"level,attr"`
	Previous int32 `xml:"minSkillLevel,attr"`
	Base     int32 `xml:"baseLevel,attr"`
	SP       int32 `xml:"sp,attr"`
	XP       int64 `xml:"exp,attr"`
	R76      int32 `xml:"rate76,attr"`
	R77      int32 `xml:"rate77,attr"`
	R78      int32 `xml:"rate78,attr"`
	R79      int32 `xml:"rate79,attr"`
	R80      int32 `xml:"rate80,attr"`
}

func (p *gamePack) loadStrikeRanks(root string, batches map[int32]map[int32]skillDefinition) error {
	raw, err := os.ReadFile(filepath.Join(root, "extra", "EnchantSkillTreeData.xml.json"))
	if err != nil {
		return err
	}
	var catalog struct {
		Rows []rankPrice `xml:"skill"`
	}
	if err = gamedata.DecodeDefinition(raw, &catalog); err != nil {
		return err
	}
	ranks := map[[2]int32]*strikeRank{}
	for _, row := range catalog.Rows {
		id := row.ID
		if id != 302 && id != 320 && id != 28 && !enchantableBuff(id) && !fighterStrike(id) && (!energySkill(id) || id == 8 || id == 50) {
			continue
		}
		d := batches[id/100*100][id]
		key := [2]int32{id, row.Rank}
		if ranks[key] != nil || d.ID != id || d.Ranks != strconv.Itoa(int(row.Base)) || row.Base <= 0 || row.SP <= 0 || row.XP <= 0 {
			return fmt.Errorf("invalid fighter price %v base %d/%s", key, row.Base, d.Ranks)
		}
		if enchantableBoon(id) {
			d.Modifier, err = d.attackModifier(row.Base)
			if err != nil {
				return err
			}
		}
		a, err := d.resolveAttack(row.Base)
		if err != nil {
			return err
		}
		price := summonSpec{ID: id, Rank: row.Rank, Base: row.Base, Previous: row.Previous, SP: row.SP, XP: row.XP, Rates: [5]int32{row.R76, row.R77, row.R78, row.R79, row.R80}}
		for _, r := range price.Rates {
			if r < 0 || r > 100 {
				return fmt.Errorf("invalid fighter rate %v", key)
			}
		}
		if err = d.applyRank(a, price); err != nil {
			return err
		}
		ranks[key] = &strikeRank{price: price, attack: *a}
	}
	if len(ranks) != 32*60+6*30 {
		return fmt.Errorf("incomplete fighter enchantments: %d", len(ranks))
	}
	p.fighterRanks = ranks
	return nil
}

// Start from the final ordinary rank. Only fields listed on the selected
// route change. Fatal Strike's Cost route also increases power.
func (d skillDefinition) applyRank(a *attackSkill, price summonSpec) error {
	bad := fmt.Errorf("invalid fighter enchantment %d/%d", d.ID, price.Rank)
	start, changes := int32(101), d.EnchantPower
	if price.Rank >= 141 {
		start, changes = 141, d.EnchantCost
	}
	index := price.Rank - start
	previous := price.Rank - 1
	if index == 0 {
		previous = price.Base
		// CT0 0.1.27 EnchantSkillTreeData uses exact equality, including
		// Hurricane Assault Cost: minSkillLevel 7, baseLevel 40.
		if d.ID == 284 && start == 141 {
			previous = 7
		}
	}
	if index < 0 || index >= 30 || price.Previous != previous {
		return bad
	}
	if d.ID == 302 || d.ID == 320 {
		if a == nil || a.id != d.ID || a.rank != price.Base || !d.applyAreaEnchant(a, start, index, changes) {
			return bad
		}
		a.rank = price.Rank
		return nil
	}
	if enchantableBuff(d.ID) {
		return d.enchantBuff(a, price.Rank, start, index, changes)
	}
	if energySkill(d.ID) && start == 101 {
		if len(d.EnchantEffects) != 1 {
			return bad
		}
		e := d.EnchantEffects[0]
		if e.Name != "EnergyDamage" || e.Critical != "15" || e.Ignore != (d.ID == 261 || d.ID == 284) {
			return bad
		}
		changes = append([]rankChange{{Name: "power", Key: e.Power}}, changes...)
	}
	var power, cost, magic, activation, hp, duration, hate, reuse bool
	for _, c := range changes {
		var value int32
		for _, tbl := range d.Tables {
			if tbl.Name != c.Key {
				continue
			}
			values := strings.Fields(tbl.Values)
			if len(values) != 30 {
				return bad
			}
			v, err := strconv.ParseInt(values[index], 10, 32)
			if c.Name == "effectPoint" && d.ID == 92 {
				v = -v
			}
			if err != nil || v <= 0 || v > 2147483647 {
				return bad
			}
			value = int32(v)
			break
		}
		if value == 0 {
			return bad
		}
		switch c.Name {
		case "effectPoint":
			if d.ID != 92 {
				return bad
			}
			a.hate, hate = value, true
		case "reuseDelay":
			if d.ID != 92 {
				return bad
			}
			a.reuse, reuse = value, true
		case "abnormalTime":
			if !singleHold(d.ID) || a.curse == nil || value > 120 {
				return bad
			}
			curse := *a.curse
			curse.life = time.Duration(value) * time.Second
			a.curse = &curse
			duration = true
		case "activateRate":
			a.activation, activation = value, true
		case "power":
			// Aggression has a Power route but its effects read effectPoint.
			// Positive combat power would incorrectly dispatch a physical hit.
			if d.ID != 28 {
				a.power = value
			}
			power = true
		case "hpConsume":
			a.hpCost, hp = value, true
		case "mpConsume":
			a.cost, cost = value, true
		case "magicLevel", "magicLvl":
			a.magicLevel, magic = value, true
		default:
			return bad
		}
	}
	if secondPhysical(d.ID) {
		if !magic || hp || duration {
			return bad
		}
		first := start == 101
		switch d.ID {
		case 92:
			if cost == first || hate != first || reuse != first || power || activation {
				return bad
			}
		case 223:
			if cost == first || power == first || activation != first || len(d.EnchantEffects) != 2 || d.EnchantEffects[0].Name != "PhysicalDamage" || d.EnchantEffects[1].Name != "DamOverTime" || d.EnchantEffects[1].Ticks != 5 || d.EnchantEffects[1].Power != "#dot" {
				return bad
			}
		case 412:
			if cost != first || activation == first || power {
				return bad
			}
		}
		a.rank = price.Rank
		return nil
	}
	if singleHold(d.ID) {
		if !magic || len(changes) != 2 || duration != (start == 101) || activation != (start == 141) {
			return bad
		}
		a.rank = price.Rank
		return nil
	}
	if !magic || hp != (start == 141 && d.ID == 81) || cost != (start == 141 && d.ID != 81) {
		return bad
	}
	if d.ID == 28 {
		if price.Base != 49 || len(changes) != 2 || power != (start == 101) || a.dealsPhysicalDamage() || a.hate != 6542 || a.activation != 60 {
			return bad
		}
		if start == 141 {
			e := d.EnchantCostEffects
			if len(e) != 2 || e[0].Name != "TargetMe" || e[0].Chance != "60" || e[1].Name != "GetAgro" || e[1].Chance != "60" || e[1].Range != "500" || e[1].Players != "true" {
				return bad
			}
		}
	} else if d.ID == 95 {
		if power || activation != (start == 101) {
			return bad
		}
	} else if stunStrike(d.ID) {
		want := 2
		if d.ID == 101 {
			want = 3
			if len(d.EnchantEffects) != want || d.EnchantEffects[2].Name != "TargetCancel" || d.EnchantEffects[2].Chance != "40" {
				return bad
			}
		}
		if len(d.EnchantEffects) != want || d.EnchantEffects[0].Name != "PhysicalDamage" || d.EnchantEffects[1].Name != "Stun" || activation != (start == 101) || power != (start == 141) {
			return bad
		}
	} else if activation || power != (start == 101 || d.ID == 190 || d.ID == 263) {
		return bad
	}
	a.rank = price.Rank
	return nil
}

func enchantableBoon(id int32) bool { return id == 1077 || id == 1085 || id == 1086 }
func enchantableBuff(id int32) bool {
	return enchantableBoon(id) || id == 112 || id == 99 || id == 111 || id == 130 || id == 131
}

func (d skillDefinition) enchantBuff(a *attackSkill, rank, start, index int32, changes []rankChange) error {
	bad := fmt.Errorf("invalid buff enchantment %d/%d", d.ID, rank)
	d.DisplayLevel = index + 1
	if a.modifier == nil || start == 141 && d.ID != 112 && d.ID != 99 && d.ID != 111 && !enchantableBoon(d.ID) {
		return bad
	}
	var keys []string
	for _, c := range changes {
		v, err := d.scalar(c.Key)
		if err != nil || v > 2147483647 || v != float64(int32(v)) {
			return bad
		}
		keys = append(keys, c.Name)
		switch c.Name {
		case "magicLevel":
			a.magicLevel = int32(v)
		case "abnormalTime":
			a.modifier.duration = time.Duration(v) * time.Second
		case "mpConsume":
			a.cost = int32(v)
		case "mpInitialConsume":
			a.initial = int32(v)
		case "reuseDelay":
			a.reuse = int32(v)
		default:
			return bad
		}
	}
	layout := "abnormalTime magicLevel"
	switch {
	case d.ID == 112 && start == 141:
		layout = "magicLevel mpConsume"
		if len(d.EnchantCostEffects) != 1 {
			return bad
		}
		effect := d.EnchantCostEffects[0]
		if effect.Name != "DefenceTrait" || effect.Bow != "40" || len(effect.Mul) != 1 || effect.Mul[0].Stat != "sDef" || effect.Mul[0].Raw != "#ench2sDef" {
			return bad
		}
		scale, err := d.scalar(effect.Mul[0].Raw)
		if err != nil || scale < 1.01 || scale > 1.10 {
			return bad
		}
		a.modifier.shieldScale = scale
	case d.ID == 130:
		// Labelled Cost in the tree. The skill changes only the movement penalty.
		layout = "magicLevel"
		if len(d.EnchantEffects) != 1 || d.EnchantEffects[0].Name != "Buff" {
			return bad
		}
		mul := d.EnchantEffects[0].Mul
		rules := a.modifier.spirit.rules
		if len(mul) != 2 || len(rules) != 2 {
			return bad
		}
		for i, op := range mul {
			v, err := d.scalar(op.Raw)
			if err != nil || op.Stat != rules[i].stat {
				return bad
			}
			rules[i].value = v
		}
	case start == 141 && (d.ID == 99 || enchantableBoon(d.ID)):
		layout = "magicLevel mpConsume mpInitialConsume"
	case start == 141 && d.ID == 111:
		layout = "magicLevel reuseDelay"
	}
	if strings.Join(keys, " ") != layout {
		return bad
	}
	a.rank = rank
	return nil
}
