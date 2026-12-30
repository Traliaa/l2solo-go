package interlude

import (
	"fmt"
	"time"
)

// CT0 spell families with executable PvE effects. Empty element means that
// the spell has no explicit attack attribute (including Mass Surrender).
type offenseSpec struct{ element, group string }

var professionOffense = map[int32]offenseSpec{
	1151: {"", ""}, 1380: {"", "DERANGEMENT"}, 1395: {"", ""}, 1398: {"", ""},
	1159: {"5", ""}, 1231: {"", "MA_DOWN"},
	1031: {"4", ""}, 1172: {"", ""},
	49: {"4", ""}, 1028: {"4", ""}, 289: {"", ""}, 1245: {"", ""},
	1069: {"", "SLEEP"}, 1394: {"", "SLEEP"}, 1201: {"", "ROOT_MAGICALLY"},
	1042: {"", "PARALYZE"}, 1170: {"", "PARALYZE"}, 1064: {"", "SILENCE"},
	65: {"", "TURN_FLEE"}, 1169: {"", "TURN_FLEE"}, 129: {"", "POISON"},
	102: {"", "SPEED_DOWN"}, 127: {"", "SPEED_DOWN"}, 1160: {"", "SPEED_DOWN"},
	115: {"", "PA_DOWN"}, 122: {"", "PD_DOWN"}, 1222: {"", "HIT_DOWN"},
	1263: {"", "MD_DOWN"}, 1269: {"", "HEAL_EFFECT_DOWN"}, 1386: {"", "CASTING_TIME_UP"},
	1336: {"", "SILENCE_ALL"}, 1337: {"", "ULTIMATE_DEBUFF"}, 1338: {"", "MULTI_DEBUFF"},
	1350: {"", ""}, 1351: {"", ""}, 1358: {"", "PD_UP"}, 1359: {"", "SPEED_UP"}, 1412: {"", ""},
	1049: {"", "TURN_PASSIVE"},
	1105: {"", ""}, 1213: {"", ""}, 1273: {"", ""}, 1381: {"", ""}, 1344: {"", ""}, 1345: {"", ""},
	1210: {"", "DOT_MP"}, 1399: {"", ""}, 1417: {"", ""},
	1174: {"1", ""}, 1288: {"", ""}, 1289: {"0", "DOT_ATTR"}, 1290: {"1", "SPEED_DOWN"}, 1291: {"2", "HEAL_EFFECT_DOWN"}, 1367: {"", "HEAL_EFFECT_DOWN"}, 1366: {"", "ULTIMATE_DEBUFF"},
	1247: {"", "HP_REGEN_DOWN"}, 1248: {"", "REUSE_DELAY_UP"}, 1360: {"", "PD_UP"}, 1361: {"", "SPEED_UP"},
	105: {"1", "SPEED_DOWN"}, 1236: {"1", "SPEED_DOWN"},
	1096: {"", "HIT_DOWN"}, 1099: {"", "SPEED_DOWN"}, 1101: {"0", "DOT_ATTR"}, 1104: {"", "ATTACK_TIME_UP"},
	1108: {"0", "DOT_ATTR"}, 1208: {"", "ROOT_MAGICALLY"}, 1209: {"", "POISON"}, 1246: {"", "SILENCE"},
	1272: {"", "TURN_FLEE"}, 1171: {"0", ""},
	1071: {"1", "ARMOR_WATER"}, 1074: {"2", "ARMOR_WIND"}, 1083: {"0", "ARMOR_FIRE"}, 1223: {"3", "ARMOR_EARTH"},
	1383: {"", "ARMOR_FIRE"}, 1384: {"", "ARMOR_WATER"}, 1385: {"", "ARMOR_WIND"},
	1230: {"0", ""}, 1235: {"1", ""}, 1239: {"2", ""},
	1264: {"4", ""}, 1265: {"4", ""}, 1266: {"5", ""}, 1267: {"5", ""},
	1274: {"", ""}, 1220: {"0", ""}, 1175: {"1", ""}, 1178: {"2", ""}, 1181: {"0", ""}, 1234: {"5", ""}, 1148: {"5", ""},
	1107: {"0", "DOT_ATTR"}, 1183: {"1", "DOT_ATTR"}, 1233: {"3", "DOT_ATTR"}, 1244: {"0", "DOT_ATTR"}, 1237: {"1", "BLEEDING"},
	1072: {"", "SLEEP"}, 1167: {"", "POISON"}, 1298: {"", "SPEED_DOWN"}, 1382: {"5", "MD_DOWN"},
}

func wizardBolt(id int32) bool { return id == 1274 || id == 1220 || id == 1175 || id == 1178 }

func summonArea(id int32) bool { return id >= 1383 && id <= 1385 }

func (d skillDefinition) bindOffense(w *attackSkill, spec offenseSpec, params map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 spell %d/%d", d.ID, w.rank)
	d.DisplayLevel = w.rank
	if d.MagicKind != "1" || d.Element != spec.element || d.Group != spec.group || len(d.Effects) == 0 || d.Conditions.Using.Kind != "" {
		return bad
	}
	if singleUndead(d.ID) != (d.Conditions.Target.Race == "UNDEAD") && d.ID != 1049 {
		return bad
	}
	if d.ID == 1288 && d.Conditions.Player.Seeds != "2" || d.ID >= 1289 && d.ID <= 1291 && d.Conditions.Player.Seed != [3]string{"FIRE,2", "WATER,2", "WIND,2"}[d.ID-1289] {
		return bad
	}
	w.element = -1
	if d.Element != "" {
		w.element = int32(d.Element[0] - '0')
		if d.ID != 1148 {
			if d.ElementPower != "20" {
				return bad
			}
			params[&w.elementPower] = d.ElementPower
		}
	}
	params[&w.escape] = d.RawEffectRange
	if d.ID == 1151 {
		if d.Mode != "A1" || d.Ranks != "16" || w.rank < 1 || w.rank > 16 || d.TargetKind != "CORPSE_MOB" || d.Reagent != "" || len(d.Effects) != 2 || d.Effects[0].Name != "HpByLevel" || d.Effects[1].Name != "ConsumeBody" || d.Effects[0].Power != "#drain" {
			return bad
		}
		params[&w.initial] = d.RawInitial
		params[&w.power] = d.Effects[0].Power
		return nil
	}
	if enemyMagic(d.ID) {
		if d.Ranks != "10" || w.rank < 1 || w.rank > 10 || len(d.Effects) != 1 || d.RawHit != "4000" {
			return bad
		}
		params[&w.initial] = d.RawInitial
		params[&w.hate] = d.EffectPoints
		if d.ID == 1398 {
			if d.Mode != "A1" || d.PvPOnly != "true" || d.TargetKind != "ONE" || d.Reagent != "" || d.Effects[0].Name != "MagicalDamageMp" {
				return bad
			}
			return nil
		}
		if d.TargetKind != "ENEMY_SUMMON" || d.Trait != "DERANGEMENT" || d.Reagent != "3031" {
			return bad
		}
		delete(params, &w.power)
		params[&w.consumeID] = d.Reagent
		params[&w.consumeCount] = d.ReagentCount
		if d.ID == 1395 {
			if d.Mode != "A1" || d.Effects[0].Name != "Unsummon" || d.Effects[0].Chance != "33" {
				return bad
			}
			params[&w.activation] = d.Effects[0].Chance
		} else {
			if d.Mode != "A2" || d.Effects[0].Name != "Betray" || d.Lifetime != "10" || d.Property != "MEN" || d.Debuff != "true" || d.Activation != "50" || d.LevelBonus != "2" {
				return bad
			}
			params[&w.activation] = d.Activation
			params[&w.levelBonus] = d.LevelBonus
		}
		return nil
	}
	switch d.ID {
	case 1105, 1031, 1069, 1172, 1175, 1178, 1181, 1220, 1274, 1201, 1159, 1231:
		params[&w.hate] = d.EffectPoints
	}
	// Seal of Flame omits magicLevel. Skill defaults to zero, not the caster level.
	if d.ID == 1108 && d.RawMagic == "" {
		delete(params, &w.magicLevel)
	}
	if d.ID == 1236 {
		params[&w.cool] = d.RawCool
	}
	if d.ID == 1298 {
		delete(params, &w.cost)
		params[&w.hpCost] = d.HPConsume
	} else if d.ID != 1108 && d.ID != 122 {
		params[&w.initial] = d.RawInitial
	}
	switch d.ID {
	case 1417:
		if d.Reagent != "3031" {
			return bad
		}
		params[&w.consumeID] = d.Reagent
		params[&w.consumeCount] = d.ReagentCount
	case 1383, 1384, 1385, 1382, 1148:
		if summonArea(d.ID) && d.Reagent != "3031" || !summonArea(d.ID) && d.Reagent != "2508" {
			return bad
		}
		params[&w.consumeID] = d.Reagent
		params[&w.consumeCount] = d.ReagentCount
	default:
		if d.Reagent != "" {
			return bad
		}
	}
	target := "ONE"
	switch d.ID {
	case 1213, 1273, 1344, 1345, 1210, 1399, 1417, 1366, 1247, 1248, 1360, 1361, 1096, 1099, 1101, 1104, 1108, 1208, 1209, 1246, 1272, 1171:
		target = "AURA"
		w.aura = true
		delete(params, &w.reach)
		params[&w.escape] = d.AreaRange
	case 1049:
		target = "AREA"
		if d.RawRange != "" || d.RawEffectRange != "" || d.AreaRange != "1000" || d.AffectLimit != "10-10" || d.Conditions.Target.Race != "UNDEAD" || d.Trait != "DERANGEMENT" {
			return bad
		}
		w.aura = true
		w.minTargets, w.extraTargets = 10, 10
		delete(params, &w.reach)
		params[&w.escape] = d.AreaRange
	case 1174:
		target = "FRONT_AREA"
		w.minTargets, w.extraTargets = 5, 12
	case 1367:
		target = "AREA"
		if d.AffectLimit != "" || d.AreaRange != "200" {
			return bad
		}
	case 1181:
		if d.Ranks != "3" || w.rank < 1 || w.rank > 3 {
			return bad
		}
		target = "AREA"
		w.minTargets, w.extraTargets = 5, 12
	case 1072, 1167:
		target = "AREA"
		w.minTargets, w.extraTargets = 9, 10
	case 1298, 1382, 1381:
		target = "AREA"
		w.minTargets, w.extraTargets = 10, 10
	case 1383, 1384, 1385:
		target = "AREA_SUMMON"
		w.minTargets, w.extraTargets = 10, 10
	}
	if d.TargetKind != target {
		return bad
	}
	if target != "ONE" {
		if w.aura {
			if d.ID != 1049 && d.AreaRange != "200" && d.AreaRange != "450" {
				return bad
			}
		} else if d.ID != 1367 && (d.AreaRange != "200" || d.AffectLimit != fmt.Sprintf("%d-%d", w.minTargets, w.extraTargets)) {
			return bad
		}
		params[&w.area] = d.AreaRange
	}
	w.overHit = d.OverHit == "true"
	e := d.Effects[0]
	switch d.ID {
	case 1274:
		if d.Ranks != "4" || w.rank < 1 || w.rank > 4 {
			return bad
		}
	case 1159:
		if d.Mode != "A1" || d.Ranks != "22" || w.rank < 1 || w.rank > 22 || len(d.Effects) != 1 || e.Name != "DeathLink" {
			return bad
		}
		return nil
	case 1231:
		if d.Mode != "A3" || d.Ranks != "28" || w.rank < 1 || w.rank > 28 || d.Priority != "0" || d.Lifetime != "3" || d.Debuff != "true" || len(d.Effects) != 1 || e.Name != "MagicalDamage" || len(d.SelfEffects) != 1 {
			return bad
		}
		self := d.SelfEffects[0]
		if self.Name != "Buff" || len(self.Mul) != 1 || self.Mul[0].Stat != "pvpMagicalDmg" || self.Mul[0].Value != "0.5" {
			return bad
		}
		return nil
	}
	if areaInstant(d.ID) {
		return d.bindAreaInstant(w, params)
	}
	if d.ID == 1417 {
		if d.Mode != "A1" || len(d.Effects) != 2 || e.Name != "MagicalDamage" || d.Effects[1].Name != "TargetCancel" {
			return bad
		}
		params[&w.activation] = d.Effects[1].Chance
		return nil
	}
	if spec.group == "" {
		if d.Mode != "A1" || len(d.Effects) != 1 {
			return bad
		}
		if d.ID == 1234 || d.ID == 289 || d.ID == 1245 {
			if e.Name != "HpDrain" {
				return bad
			}
			var err error
			w.drain, err = d.scalar(e.Power)
			want := .8
			if d.ID == 1234 {
				want = .4
			}
			if err != nil || w.drain != want {
				return bad
			}
		} else if d.ID == 1399 {
			if e.Name != "MagicalDamageMp" {
				return bad
			}
		} else if e.Name != "MagicalDamage" {
			return bad
		}
		return nil
	}
	automatic := d.ID == 1289 || d.ID == 1291
	// Horror has a fear effect but omits isDebuff in CT0.
	debuff := d.Debuff == "true" || d.ID == 65 && d.Debuff == ""
	if d.Mode != "A2" || !debuff || !automatic && d.Property != "MEN" && d.Property != "CON" {
		return bad
	}
	combined := d.ID == 1210 || d.ID >= 1289 && d.ID <= 1291 || d.ID == 1237 || d.ID == 105 || d.ID == 1236
	if !combined {
		delete(params, &w.power)
	}
	if automatic {
		if d.Activation != "" || d.Property != "" {
			return bad
		}
	} else {
		params[&w.activation] = d.Activation
		params[&w.levelBonus] = d.LevelBonus
	}
	c := &npcCurse{group: d.Group, con: d.Property == "CON"}
	params[&c.priority] = d.Priority
	secs, err := d.scalar(d.Lifetime)
	if err != nil || secs > 120 {
		return bad
	}
	c.life = time.Duration(secs) * time.Second
	w.curse = c
	if combined {
		if len(d.Effects) != 2 || d.ID == 1210 && e.Name != "MagicalDamageMp" || d.ID != 1210 && e.Name != "MagicalDamage" {
			return bad
		}
		e = d.Effects[1]
	} else if d.ID != 1336 && d.Group != "SLEEP" && d.Group != "ROOT_MAGICALLY" && len(d.Effects) != 1 {
		return bad
	}
	switch d.Group {
	case "ARMOR_FIRE", "ARMOR_WATER", "ARMOR_WIND", "ARMOR_EARTH":
		i := map[string]int{"ARMOR_FIRE": 0, "ARMOR_WATER": 1, "ARMOR_WIND": 2, "ARMOR_EARTH": 3}[d.Group]
		names := [4]string{"fireRes", "waterRes", "windRes", "earthRes"}
		if e.Name != "Debuff" || e.Sub.Stat != names[i] || e.Add.Stat != names[i^1] {
			return bad
		}
		sub, err := d.scalar(e.Sub.Raw)
		if err != nil {
			return err
		}
		add, err := d.scalar(e.Add.Value)
		if err != nil {
			return err
		}
		c.resist[i], c.resist[i^1] = -sub, add
	case "DOT_MP":
		if e.Name != "ManaDamOverTime" || e.Ticks != 5 {
			return bad
		}
		c.value, err = d.scalar(e.Power)
		c.period = 5 * 666 * time.Millisecond
	case "DOT_ATTR", "BLEEDING", "POISON":
		if e.Name != "DamOverTime" || e.Ticks <= 0 {
			return bad
		}
		c.period = time.Duration(e.Ticks) * 666 * time.Millisecond
		c.value, err = d.scalar(e.Power)
	case "ROOT_MAGICALLY":
		c.blocksTrait = true
		if d.Trait != "HOLD" || len(d.Effects) != 2 || e.Name != "Root" || d.Effects[1].Name != "DefenceTrait" || d.Effects[1].ResistHold != "100" {
			return bad
		}
	case "PARALYZE":
		if e.Name != "Paralyze" || d.Trait != "PARALYZE" {
			return bad
		}
	case "SILENCE":
		if e.Name != "Mute" {
			return bad
		}
	case "TURN_PASSIVE":
		if e.Name != "Passive" {
			return bad
		}
	case "TURN_FLEE":
		if e.Name != "Fear" {
			return bad
		}
	case "HIT_DOWN":
		if e.Name != "Debuff" || e.Sub.Stat != "accCombat" {
			return bad
		}
		c.value, err = d.scalar(e.Sub.Raw)
	case "SLEEP":
		c.blocksTrait = true
		if d.Trait != "SLEEP" || len(d.Effects) != 2 || e.Name != "Sleep" || d.Effects[1].Name != "DefenceTrait" || d.Wake != "true" || d.Effects[1].ResistSleep != "100" {
			return bad
		}
	case "HP_REGEN_DOWN":
		if e.Name != "Debuff" || len(e.Mul) != 1 || e.Mul[0].Stat != "regHp" || e.Mul[0].Raw != "0" {
			return bad
		}
	case "REUSE_DELAY_UP":
		if e.Name != "Debuff" || len(e.Mul) != 2 || e.Mul[0].Stat != "mReuse" || e.Mul[1].Stat != "pReuse" || e.Mul[0].Raw != e.Mul[1].Raw {
			return bad
		}
		c.value, err = d.scalar(e.Mul[0].Raw)
	case "SILENCE_ALL":
		if len(d.Effects) != 2 || e.Name != "Mute" || d.Effects[1].Name != "PhysicalMute" || d.Trait != "DERANGEMENT" {
			return bad
		}
	case "MULTI_DEBUFF":
		if d.spirit == nil || len(d.spirit.Add) != 2 || d.spirit.Add[0].Stat != "cancelVuln" || d.spirit.Add[0].Raw != "30" || d.spirit.Add[1].Stat != "debuffVuln" || d.spirit.Add[1].Raw != "30" || e.Name != "ManaDamOverTime" || e.Ticks != 5 || e.Power != "24" || len(e.Mul) != 2 || e.Mul[0].Stat != "magicalMpConsumeRate" || e.Mul[0].Raw != "1.3" || e.Mul[1].Stat != "physicalMpConsumeRate" || e.Mul[1].Raw != "1.1" || d.Trait != "DERANGEMENT" {
			return bad
		}
		c.value = 24
		c.period = time.Duration(e.Ticks) * 666 * time.Millisecond
	case "ULTIMATE_DEBUFF":
		if d.ID == 1337 {
			if e.Name != "Debuff" || len(e.Mul) != 5 || e.Sub.Stat != "rEvas" || e.Sub.Raw != "6" || d.Trait != "DEATH" {
				return bad
			}
			for i, m := range e.Mul {
				if m.Stat != [5]string{"runSpd", "pDef", "mAtk", "mAtkSpd", "mCritRate"}[i] || m.Raw != [5]string{"0.9", "0.7", "0.7", "0.8", "0.7"}[i] {
					return bad
				}
			}
			c.abyss = true
			c.value = 1
			break
		}
		if e.Name != "Debuff" || len(e.Mul) != 6 || e.Sub.Stat != "accCombat" || e.Sub.Raw != "6" || d.Trait != "DEATH" {
			return bad
		}
		for i, m := range e.Mul {
			if m.Stat != [6]string{"pAtk", "runSpd", "mDef", "pAtkSpd", "critRate", "critDmg"}[i] || m.Raw != [6]string{"0.9", "0.8", "0.7", "0.7", "0.7", "0.7"}[i] {
				return bad
			}
		}
		c.value = .7
	case "PA_DOWN", "PD_DOWN", "CASTING_TIME_UP", "HEAL_EFFECT_DOWN", "PD_UP", "SPEED_UP", "SPEED_DOWN", "MD_DOWN", "ATTACK_TIME_UP":
		if e.Name != "Debuff" || len(e.Mul) != 1 || e.Mul[0].Stat != map[string]string{"PA_DOWN": "pAtk", "PD_DOWN": "pDef", "CASTING_TIME_UP": "mAtkSpd", "HEAL_EFFECT_DOWN": "healEffect", "PD_UP": "pDef", "SPEED_UP": "runSpd", "SPEED_DOWN": "runSpd", "MD_DOWN": "mDef", "ATTACK_TIME_UP": "pAtkSpd"}[d.Group] {
			return bad
		}
		c.value, err = d.scalar(e.Mul[0].Raw)
	default:
		return bad
	}
	return err
}

func (n *npc) spellDefence(now time.Time) float64 {
	return n.shadeDefence(now) * n.activeFactor("MD_DOWN", now) * n.activeFactor("ULTIMATE_DEBUFF", now)
}
func (n *npc) activeFactor(group string, now time.Time) float64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	if group == "PD_UP" {
		return n.physicalDebuffs(now)
	}
	if c, ok := n.curses[group]; ok && now.Before(c.until) {
		return c.value
	}
	return 1
}

// Skill.getPower(Creature, Creature, ...) keeps the fractional power through
// calcMagicDam. Never modify a shared attack definition with a caster value.
func (w *attackSkill) magicPower(hp, maxHP float64) float64 {
	if w.id != 1159 {
		return float64(w.power)
	}
	if maxHP <= 0 {
		return 0
	}
	return float64(w.power) * (2 - 2*hp/maxHP)
}

// Aura Flare applies its SELF scope after damage, including against NPCs.
// Only the caster's subsequent PvP magic is affected.
func (w *attackSkill) flareEffect(now time.Time) herbEffect {
	return herbEffect{id: w.id, level: w.rank, group: "MA_DOWN", duration: 3 * time.Second, until: now.Add(3 * time.Second)}
}
func (s *play) applyFlare(w *attackSkill, now time.Time) error {
	if s.applyModifier(now, w.flareEffect(now)) {
		return s.send(s.effects(now))
	}
	return nil
}
