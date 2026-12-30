package interlude

import (
	"strconv"
	"strings"
	"time"
)

// Called with a fresh copy of the last ordinary rank. Zero is a valid
// activateRate for both Spoil Festival routes, unlike a missing table.
func (d skillDefinition) applyAreaEnchant(a *attackSkill, start, index int32, changes []rankChange) bool {
	params := make(map[string]string, len(changes))
	for _, c := range changes {
		if c.Name == "" || c.Key == "" || params[c.Name] != "" {
			return false
		}
		params[c.Name] = c.Key
	}
	read := func(name, key string) int32 {
		if params[name] != key {
			return -1
		}
		for _, t := range d.Tables {
			if t.Name != key {
				continue
			}
			values := strings.Fields(t.Values)
			if len(values) != 30 {
				return -1
			}
			v, err := strconv.ParseInt(values[index], 10, 32)
			if err != nil {
				return -1
			}
			return int32(v)
		}
		return -1
	}
	magic := read("magicLevel", "#enchMagicLvl")
	if magic != 76+index/3 {
		return false
	}
	if d.ID == 320 {
		if a.rank != 10 || a.cpPercent != 30 || len(params) != 2 || len(d.EnchantEffects) != 0 || len(d.EnchantCostEffects) != 0 {
			return false
		}
		// DocumentSkill falls back to the last ordinary effects node. The
		// CpDamPercent parameter #power therefore stays at rank 10 even when
		// enchant1 overrides Skill.power. Neither is physical HP damage.
		if start == 101 {
			power := read("power", "#ench1Power")
			if power < 30 || power > 57 {
				return false
			}
			a.wrathPower = power
		} else {
			cost := read("mpConsume", "#ench2MpConsume")
			if cost <= 0 || cost >= a.cost {
				return false
			}
			a.cost = cost
		}
		a.magicLevel = magic
		return true
	}
	if a.rank != 9 || len(params) != 12 || params["abnormalLevel"] != "3" || params["basicProperty"] != "MEN" || params["element"] != "3" || params["elementPower"] != "20" || params["isDebuff"] != "true" || params["lvlBonusRate"] != "1" || params["offensive"] != "true" || params["operateType"] != "A2" {
		return false
	}
	effects := d.EnchantEffects
	key := "#ench1ActivateRates"
	if start == 141 {
		effects = d.EnchantCostEffects
		key = "#ench2ActivateRates"
	}
	rate := read("activateRate", key)
	if rate < 0 || rate > 100 || len(effects) != 2 || effects[1].Name != "Spoil" {
		return false
	}
	c := &npcCurse{priority: 3, group: params["abnormalType"]}
	e := effects[0]
	if start == 101 {
		if c.group != "ATTACK_TIME_UP" || params["abnormalTime"] != "30" || e.Name != "Debuff" || len(e.Mul) != 1 || e.Mul[0].Stat != "pAtkSpd" || strings.TrimSpace(e.Mul[0].Raw) != "0.77" {
			return false
		}
		c.value, c.life = .77, 30*time.Second
	} else {
		if c.group != "DOT_ATTR" || params["abnormalTime"] != "15" || e.Name != "DamOverTime" || e.Power != "118" || e.Ticks != 5 {
			return false
		}
		c.value, c.life, c.period = 118, 15*time.Second, 5*666*time.Millisecond
	}
	a.magicLevel, a.activation, a.levelBonus = magic, rate, 1
	a.element, a.elementPower, a.cleansable, a.curse = 3, 20, true, c
	return true
}
