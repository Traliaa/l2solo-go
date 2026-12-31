// CT0 0.1.27 Spirit Totems, Lionheart, Infernal Form and Zealot.
// See NOTICE. Resolve repeated XML operations independently, including HP gates.
package interlude

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func spiritTotem(id int32) bool {
	switch id {
	case 76, 83, 109, 282, 292, 298, 425:
		return true
	}
	return false
}

type combatBuff struct {
	group, seconds, layout string
	ranks                  int32
}

func shieldMirror(id int32) bool { return id == 350 || id == 351 }

var combatBuffs = map[int32]combatBuff{
	439: {"COUNTER_SKILL", "300", "+vengeancePdam", 1},
	446: {"AVOID_SKILL", "5", "+pSkillEvas", 1},
	447: {"COUNTER_SKILL", "5", "+vengeancePdam", 1},
	355: {"FOCUS_DAGGER", "120", "*critRate *blowRate *critDmgPos *critDmgPos", 1},
	356: {"FOCUS_DAGGER", "120", "*critRatePos *critRatePos *critRatePos", 1},
	357: {"FOCUS_DAGGER", "120", "*critDmgPos *critDmgPos *critDmgPos", 1},
	350: {"REFLECT_ABNORMAL", "300", "+reflectSkillPhysic +reflectSkillMagic", 1},
	351: {"REFLECT_ABNORMAL", "300", "+reflectSkillPhysic +reflectSkillMagic", 1},
	4:   {"SPEED_UP_SPECIAL", "15", "+runSpd", 2},
	82:  {"MAJESTY", "300", "-rEvas *pDef", 3},
	94:  {"PA_UP_SPECIAL", "90", "+accCombat -rEvas *pAtk *pAtk *pAtk *pDef", 2},
	99:  {"ATTACK_SPEED_UP_BOW", "1200", "*pAtkSpd", 2},
	111: {"AVOID_UP_SPECIAL", "30", "+rEvas -cancelVuln", 2},
	130: {"THRILL_FIGHT", "300", "*runSpd *pAtkSpd", 2},
	131: {"AB_HAWK_EYE", "300", "+accCombat *pDef", 3},
	139: {"PINCH", "90", "*pDef", 3},
	176: {"PINCH", "90", "+accCombat *pAtk *pAtk *pAtk", 3},
	406: {"POSSESSION", "60", "+accCombat +runSpd +critRate *pDef *mDef *pAtkSpd *critDmg *healEffect", 3},
	413: {"SNIPE", "120", "+pAtk -pAtkRange *pAtkSpd", 8},
	414: {"SNIPE", "120", "+pAtk +accCombat *pAtkSpd *critDmg", 8},
}

func fighterSpirit(id int32) bool {
	return combatBuffs[id].ranks != 0 || spiritTotem(id) || id == 287 || id == 420 || id == 423
}
func pinchSkill(id int32) bool { return id == 420 || id == 139 || id == 176 || id == 406 }
func bowSpirit(id int32) bool  { return id == 413 || id == 414 }

type spiritOp struct {
	Side []focusCondition `xml:"and>player"`
	And  []struct {
		Kind string `xml:"kind,attr"`
		Slot string `xml:"slot,attr"`
	} `xml:"and>using"`
	Stat  string `xml:"stat,attr"`
	Raw   string `xml:",chardata"`
	Value string `xml:"value"`
	Using struct {
		Kind string `xml:"kind,attr"`
	} `xml:"using"`
	Player struct {
		Front  string `xml:"front,attr"`
		Behind string `xml:"behind,attr"`
		HP     int32  `xml:"hp,attr"`
	} `xml:"player"`
}
type spiritXML struct {
	ID  int32      `xml:"id,attr"`
	Add []spiritOp `xml:"effects>effect>add"`
	Sub []spiritOp `xml:"effects>effect>sub"`
	Mul []spiritOp `xml:"effects>effect>mul"`
}
type spiritRule struct {
	sector       int
	twoHand, add bool
	stat         string
	weapons      []string
	hp           int32
	value        float64
}
type spiritSpec struct {
	rules []spiritRule
	lion  float64
}

func loadSpiritOps(root string, lo int32, ops map[int32]spiritXML) error {
	var batch struct {
		Skills []spiritXML `xml:"skill"`
	}
	path := filepath.Join(root, "data/stats/skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
	if err := readDataXML(path, &batch); err != nil {
		return err
	}
	for _, d := range batch.Skills {
		if fighterSpirit(d.ID) || protection(d.ID) || careerChant(d.ID) || memberBlessing(d.ID) || d.ID == 1338 || servitorBuff(d.ID) || d.ID == 341 {
			ops[d.ID] = d
		}
	}
	return nil
}

func (d skillDefinition) bindSpirit(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected fighter spirit %d/%d", d.ID, w.rank)
	d.DisplayLevel = w.rank
	rank, err := d.scalar(d.Priority)
	if err != nil || rank != float64(w.rank) || w.rank < 1 || w.rank > max(3, combatBuffs[d.ID].ranks) || d.TargetKind != "SELF" || d.Mode != "A2" || d.MagicKind != "" || d.Reagent != "" || len(d.Effects) == 0 {
		return bad
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	group, seconds := "POSSESSION", "120"
	spec := new(spiritSpec)
	if desc, ok := combatBuffs[d.ID]; ok {
		if reactionSkill(d.ID) && (d.Conditions.Using.Kind != "" || len(d.Effects) != 1 || d.Effects[0].Name != "Buff") {
			return bad
		}
		if daggerFocus(d.ID) {
			kind := "DAGGER,DUALDAGGER"
			if d.ID == 355 {
				kind = "DAGGER"
			}
			if d.Conditions.Using.Kind != kind || len(d.Effects) != 1 || d.Effects[0].Name != "Buff" {
				return bad
			}
		}
		if shieldMirror(d.ID) && (d.Conditions.Using.Kind != "SHIELD" || len(d.Effects) != 1 || d.Effects[0].Name != "Buff") {
			return bad
		}
		if w.rank > desc.ranks || pinchSkill(d.ID) != (d.Conditions.Player.HP == "30") || bowSpirit(d.ID) != (d.Conditions.Using.Kind == "BOW") {
			return bad
		}
		group, seconds = desc.group, desc.seconds
		if d.ID == 99 {
			p[&w.initial] = d.RawInitial
		}
	} else {
		switch d.ID {
		case 287:
			group, seconds = "RESIST_SPIRITLESS", "60"
			e := d.Effects[0]
			if len(d.Effects) != 2 || e.Name != "DefenceTrait" || e.ResistShock != "#traits" || e.ResistHold != e.ResistShock || e.ResistSleep != e.ResistShock || e.ResistParalyze != e.ResistShock || d.Effects[1].Name != "Buff" {
				return bad
			}
			pct, err := d.scalar(e.ResistShock)
			if err != nil || pct >= 100 {
				return bad
			}
			spec.lion = float64((float32(pct) + 100) / 100)
		case 420:
			group, seconds = "PD_UP_SPECIAL", "60"
			if d.Conditions.Player.HP != "30" {
				return bad
			}
			p[&w.hpCost] = d.HPConsume
		case 423:
			group, seconds = "HOLY_ATTACK", "300"
		default:
			if w.rank != 1 || d.Conditions.Using.Kind != "DUALFIST" {
				return bad
			}
			if d.ID == 292 {
				seconds = "180"
			}
		}
	}
	if d.Group != group || d.Lifetime != seconds {
		return bad
	}
	duration, err := time.ParseDuration(seconds + "s")
	if err != nil {
		return err
	}
	w.modifier = &attackModifier{duration: duration, group: group, priority: w.rank, spirit: spec}
	if d.spirit == nil {
		return bad
	}
	if err := d.spirit.bind(d, w); err != nil {
		return err
	}

	return nil
}

func (x spiritXML) bind(d skillDefinition, w *attackSkill) error {
	bad := fmt.Errorf("invalid fighter effects %d/%d", d.ID, w.rank)
	if x.ID != d.ID {
		return bad
	}
	expected := map[int32]string{
		76: "*pAtk *critDmg *runSpd", 83: "+accCombat *runSpd", 109: "-rEvas *pDef *mDef *runSpd", 282: "+accCombat *pAtkSpd", 287: "-cancelVuln",
		292: "+accCombat +critRate +critRate *pAtk", 298: "+rEvas -accCombat *pAtk *runSpd", 425: "+accCombat +critRate *critDmg",
		420: "+runSpd +accCombat +critRate *pAtkSpd *critDmg *healEffect", 423: "+firePower *fireRes",
	}
	if desc, ok := combatBuffs[d.ID]; ok {
		expected[d.ID] = desc.layout
	}
	var keys []string
	for i, ops := range [][]spiritOp{x.Add, x.Sub, x.Mul} {
		for _, op := range ops {
			key := string("+-*"[i]) + op.Stat
			keys = append(keys, key)
			raw := strings.TrimSpace(op.Raw)
			if op.Value != "" {
				raw = op.Value
			}
			v, err := d.scalar(raw)
			if err != nil {
				return err
			}
			if i == 1 {
				v = -v
			}
			r := spiritRule{add: i == 0, stat: op.Stat, value: v, hp: op.Player.HP}
			if op.Stat == "critDmgPos" || op.Stat == "critRatePos" {
				r.sector = op.focusSector()
				expectedSector := len(keys) - 1
				if d.ID == 355 {
					expectedSector = (len(keys) - 3) * 2
				}
				if r.sector < 0 || r.sector != expectedSector {
					return bad
				}
			}
			if d.ID == 292 {
				thresholds := [...]int32{0, 60, 30, 60}
				if len(keys) > len(thresholds) || r.hp != thresholds[len(keys)-1] {
					return bad
				}
			} else if r.hp != 0 {
				return bad
			}
			if reactionSkill(d.ID) && (v > 100 || float64(int32(v)) != v || op.Using.Kind != "" || len(op.And) > 0) {
				return bad
			}
			if shieldMirror(d.ID) {
				if op.Using.Kind != "SHIELD" || len(op.And) != 0 || v > 100 || float64(int32(v)) != v {
					return bad
				}
			} else if op.Using.Kind != "" {
				r.weapons = strings.Split(op.Using.Kind, ",")
			}
			for _, cond := range op.And {
				switch {
				case cond.Kind != "":
					r.weapons = strings.Split(cond.Kind, ",")
				case cond.Slot == "lrhand":
					r.twoHand = true
				default:
					return bad
				}
			}
			if op.Stat == "firePower" {
				w.modifier.factor = v
			}
			w.modifier.spirit.rules = append(w.modifier.spirit.rules, r)
		}
	}
	if strings.Join(keys, " ") != expected[d.ID] {
		return bad
	}
	return nil
}

type spiritStats struct {
	reactions                                                            skillReactions
	focus                                                                focusFactors
	criticalRate, blowRate                                               float64
	mirrorPhys, mirrorMagic                                              int32
	attackAdd                                                            float64
	rangeAdd                                                             int32
	attack, defence, magicDef, speed, run, criticalDamage, heal, fireRes float64
	accuracy, evasion, crit, runAdd, cancel, fire                        int32
	lion                                                                 float64
}

func (t template) spiritStats() spiritStats {
	v := spiritStats{criticalRate: 1, blowRate: 1, attack: 1, defence: 1, magicDef: 1, speed: 1, run: 1, criticalDamage: 1, heal: 1, fireRes: 1}
	if t.boosts[368].id == 368 {
		v.cancel -= 80
	}
	if wardChant(t.boosts) {
		v.cancel -= 30
	}
	if t.boosts[341].id == 341 {
		v.cancel -= 60
	}
	for _, h := range t.boosts {
		if h.spirit == nil {
			continue
		}
		if h.spirit.lion != 0 {
			v.lion = h.spirit.lion
		}
		for _, r := range h.spirit.rules {
			if r.twoHand && !t.pass.twoHand || len(r.weapons) > 0 && !slices.Contains(r.weapons, t.pass.weapon) || r.hp != 0 && (t.hp <= 0 || t.pass.currentHP*100 > float64(r.hp)*t.hp) {
				continue
			}
			switch r.stat {
			case "pSkillEvas":
				v.reactions.dodge += int32(r.value)
			case "vengeancePdam":
				v.reactions.counter += int32(r.value)
			case "reflectSkillPhysic":
				if t.pass.shield {
					v.mirrorPhys += int32(r.value)
				}
			case "reflectSkillMagic":
				if t.pass.shield {
					v.mirrorMagic += int32(r.value)
				}
			case "pAtk":
				if r.add {
					v.attackAdd += r.value
				} else {
					v.attack *= r.value
				}
			case "pAtkRange":
				v.rangeAdd += int32(r.value)
			case "pDef":
				v.defence *= r.value
			case "mDef":
				v.magicDef *= r.value
			case "runSpd":
				if r.add {
					v.runAdd += int32(r.value)
				} else {
					v.run *= r.value
				}
			case "pAtkSpd":
				v.speed *= r.value
			case "accCombat":
				v.accuracy += int32(r.value)
			case "rEvas":
				v.evasion += int32(r.value)
			case "critRate":
				if r.add {
					v.crit += int32(r.value)
				} else {
					v.criticalRate *= r.value
				}
			case "blowRate":
				v.blowRate *= r.value
			case "critDmgPos":
				v.focus.damage[r.sector] = r.value
			case "critRatePos":
				v.focus.rate[r.sector] = r.value
			case "critDmg":
				v.criticalDamage *= r.value
			case "healEffect":
				v.heal *= r.value
			case "firePower":
				v.fire += int32(r.value)
			case "fireRes":
				v.fireRes *= r.value
			case "cancelVuln":
				v.cancel += int32(r.value)
			}
		}
	}
	return v
}

// CT0 Heal applies HEAL_EFFECT to the recipient before the HP cap.
// Regeneration, drains and periodic potions still use recoverHP directly.
func (s *play) healAmount(amount float64) float64 {
	if !s.tombAffliction.until[3].IsZero() {
		return 0
	}
	if s.boosts[342].id == 342 {
		amount *= .7
	}
	if s.boosts[341].id == 341 {
		amount *= 1.3
	}
	if s.boosts[420].spirit != nil || s.boosts[406].spirit != nil {
		amount *= template{boosts: s.boosts}.spiritStats().heal
	}
	return amount
}
