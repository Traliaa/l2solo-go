package interlude

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"time"
)

// Allow only the audited CT0 combinations. All numeric values come from the pack.
type monsterDotSpec struct {
	target, group, instant, property string
	magic                            bool
}

var monsterDotSpecs = map[int32]monsterDotSpec{
	4046: {"ONE", "SLEEP", "", "WIT", true},
	4047: {"ONE", "ROOT_MAGICALLY", "", "WIT", true},
	4072: {"AURA", "STUN", "PhysicalDamage", "CON", false},
	4073: {"ONE", "STUN", "PhysicalDamage", "CON", false},
	4075: {"ONE", "STUN", "", "CON", false},
	4118: {"AREA", "PARALYZE", "", "MEN", true},
	4120: {"ONE", "STUN", "PhysicalDamage", "CON", false},
	4035: {"ONE", "POISON", "", "CON", true},
	4036: {"AREA", "POISON", "", "CON", true},
	4088: {"ONE", "BLEEDING", "", "CON", true},
	4179: {"ONE", "", "PhysicalDamage", "", false},
	4180: {"ONE", "STUN", "PhysicalDamage", "CON", false},
	4181: {"ONE", "", "FatalBlow", "", false},
	4719: {"ONE", "", "PhysicalDamage", "", false},
	4720: {"ONE", "", "PhysicalDamage", "", false},
	4721: {"ONE", "", "PhysicalDamage", "", false},
	4722: {"ONE", "", "PhysicalDamage", "", false},
	4723: {"ONE", "", "PhysicalDamage", "", false},
	4724: {"ONE", "STUN", "PhysicalDamage", "CON", false},
	4725: {"ONE", "STUN", "PhysicalDamage", "CON", false},
	4726: {"ONE", "STUN", "PhysicalDamage", "CON", false},
	4727: {"ONE", "STUN", "PhysicalDamage", "CON", false},
	4728: {"ONE", "STUN", "PhysicalDamage", "CON", false},
	4729: {"ONE", "", "FatalBlow", "", false},
	4730: {"ONE", "", "FatalBlow", "", false},
	4731: {"ONE", "", "FatalBlow", "", false},
	4732: {"ONE", "", "FatalBlow", "", false},
	4733: {"ONE", "", "FatalBlow", "", false},
	4186: {"ONE", "ROOT_MAGICALLY", "", "MEN", false},
	4197: {"AREA", "ROOT_MAGICALLY", "", "MEN", false},
	4202: {"ONE", "ROOT_MAGICALLY", "", "MEN", false},
	4189: {"ONE", "PARALYZE", "", "MEN", false},
	4205: {"ONE", "PARALYZE", "", "MEN", false},
	4183: {"AURA", "PA_DOWN", "", "MEN", false},
	4184: {"AURA", "ATTACK_TIME_UP", "", "MEN", false},
	4185: {"ONE", "SLEEP", "", "MEN", false},
	4187: {"ONE", "SPEED_DOWN", "", "MEN", false},
	4196: {"ONE", "SPEED_DOWN", "MagicalDamage", "MEN", false},
	4200: {"ONE", "ATTACK_TIME_UP", "", "MEN", false},
	4201: {"ONE", "SLEEP", "", "MEN", false},
	4203: {"ONE", "SPEED_DOWN", "", "MEN", false},
	4171: {"AURA", "", "PhysicalDamage", "", false},
	4172: {"AURA", "STUN", "PhysicalDamage", "CON", false},
	4177: {"AURA", "", "DispelAll", "", false},
	4178: {"AREA", "", "MagicalDamage", "", false},
	4314: {"AREA", "", "MagicalDamage", "", false},
	4478: {"AREA", "", "MagicalDamage", "", false},
	4734: {"AURA", "", "PhysicalDamage", "", false},
	4735: {"AURA", "", "PhysicalDamage", "", false},
	4736: {"AURA", "", "PhysicalDamage", "", false},
	4737: {"AURA", "", "PhysicalDamage", "", false},
	4738: {"AURA", "", "PhysicalDamage", "", false},
	4994: {"AREA", "", "PhysicalDamage", "", false},
	5117: {"AURA", "STUN", "PhysicalDamage", "CON", false},
	5118: {"AURA", "", "DispelByCategory", "", false},
	4182: {"AURA", "POISON", "", "CON", false},
	4188: {"ONE", "BLEEDING", "", "CON", false},
	4190: {"ONE", "DOT_MP", "", "MEN", false},
	4191: {"ONE", "", "MagicalDamage", "", false},
	4192: {"ONE", "", "HpDrain", "", false},
	4193: {"ONE", "", "HpDrain", "", false},
	4194: {"ONE", "", "MagicalDamage", "", false},
	4195: {"ONE", "", "MagicalDamage", "", false},
	4198: {"ONE", "POISON", "", "CON", false},
	4204: {"ONE", "BLEEDING", "", "CON", false},
	4579: {"ONE", "BLEEDING", "FatalBlow", "CON", false},
	4606: {"ONE", "POISON", "PhysicalDamage", "MEN", false},
}

func monsterRanks(id int32) int32 {
	switch id {
	case 4478, 4994, 5117, 5118:
		return 1
	}
	return 12
}
func (w *attackSkill) physicalDot() bool {
	spec, ok := monsterDotSpecs[w.id]
	return ok && !spec.magic
}

func (p *gamePack) readMonsterDots(root string) error {
	index := make(map[[2]int32]*attackSkill)
	expected := 0
	for id := range monsterDotSpecs {
		expected += int(monsterRanks(id))
	}
	for _, lo := range []int{4000, 4100, 4200, 4300, 4400, 4500, 4600, 4700, 4900, 5100} {
		var batch struct {
			Skills []skillDefinition `xml:"skill"`
		}
		file := fmt.Sprintf("%05d-%05d.xml", lo, lo+99)
		if err := readDataXML(filepath.Join(root, "data/stats/skills", file), &batch); err != nil {
			return err
		}
		for _, d := range batch.Skills {
			spec, ok := monsterDotSpecs[d.ID]
			if !ok {
				continue
			}
			mode, debuff := "A2", "true"
			if spec.group == "" {
				mode, debuff = "A1", ""
			}
			limit := monsterRanks(d.ID)
			magic := ""
			if spec.magic {
				magic = "1"
			} else if d.ID == 5117 || d.ID == 5118 {
				magic = "2"
			}
			if d.Ranks != strconv.Itoa(int(limit)) || d.Mode != mode || d.TargetKind != spec.target || d.Group != spec.group || d.Debuff != debuff || d.Property != spec.property ||
				d.MagicKind != magic && (magic != "" || d.MagicKind != "0") {
				return fmt.Errorf("invalid CT0 monster skill %d", d.ID)
			}
			for rank := int32(1); rank <= limit; rank++ {
				d.DisplayLevel = rank
				w, err := d.monsterDot(spec)
				if err != nil {
					return fmt.Errorf("monster skill %d/%d: %w", d.ID, rank, err)
				}
				key := [2]int32{d.ID, rank}
				if index[key] != nil {
					return fmt.Errorf("duplicate monster skill %d", d.ID)
				}
				w.trait = d.Trait
				w.cleansable = d.Debuff == "true" && d.CanDispel != "false"
				w.reflectable = d.Debuff == "true" && d.Activation != "" && d.Activation != "-1"
				index[key] = w
			}
		}
	}
	if len(index) != expected {
		return fmt.Errorf("incomplete CT0 monster damage over time skills")
	}
	p.dots = index
	return nil
}

func (d skillDefinition) monsterDot(spec monsterDotSpec) (*attackSkill, error) {
	i := 0
	if spec.instant != "" {
		if len(d.Effects) == 0 || d.Effects[0].Name != spec.instant {
			return nil, fmt.Errorf("expected %s", spec.instant)
		}
		i++
	}
	w := &attackSkill{id: d.ID, rank: d.DisplayLevel}
	var err error
	if spec.group == "" {
		if len(d.Effects) != 1 {
			return nil, fmt.Errorf("unexpected extra raid effect")
		}
		if spec.instant == "HpDrain" {
			w.drain, err = d.scalar(d.Effects[0].Power)
			if err != nil || w.drain > 1 {
				return nil, fmt.Errorf("invalid HP drain")
			}
		}
	}
	// Skill defaults for the two short-range raid attacks. Their affectRange
	// also supplies the launch escape check, even for the ONE target handler.
	var priority int32
	params := map[*int32]string{
		&w.magicLevel: d.RawMagic,
		&w.hit:        d.RawHit, &w.cost: d.RawCost,
	}
	if spec.group != "" {
		params[&priority] = d.Priority
		params[&w.activation] = d.Activation
	}
	if spec.target == "AURA" || d.ID >= 4182 && d.ID <= 4190 {
		w.reach = -1
		params[&w.escape] = d.AreaRange
	} else {
		params[&w.reach] = d.RawRange
		params[&w.escape] = d.RawEffectRange
	}
	w.element = -1
	if d.Element != "" && d.Element != "-1" {
		if len(d.Element) != 1 || d.Element[0] < '0' || d.Element[0] > '5' {
			return nil, fmt.Errorf("invalid element %q", d.Element)
		}
		w.element = int32(d.Element[0] - '0')
	}
	if d.ElementPower != "" {
		params[&w.elementPower] = d.ElementPower
	}
	if spec.target != "ONE" {
		params[&w.area] = d.AreaRange
	}
	if spec.magic || d.ID == 4072 || d.ID == 4073 || d.ID == 4075 || d.ID == 4120 || d.ID == 4579 || d.ID == 4606 {
		params[&w.reuse] = d.RawDelay
		params[&w.levelBonus] = d.LevelBonus
	}
	if spec.instant == "DispelByCategory" {
		e := d.Effects[0]
		if e.Slot != "buff" || e.Rate != "25" || e.Max != "5" {
			return nil, fmt.Errorf("unexpected dispel parameters")
		}
	}
	// Shock 4073 has an unused MP table. Skill.java defaults the missing field to zero.
	if (d.ID == 4073 || d.ID == 5118) && d.RawCost == "" {
		delete(params, &w.cost)
	}
	if d.ID == 5117 || d.ID == 5118 || d.ID == 4994 {
		params[&w.reuse] = d.RawDelay
	}
	if d.ID == 5117 {
		params[&w.levelBonus] = d.LevelBonus
	}
	if spec.instant != "" && spec.instant != "DispelByCategory" && spec.instant != "DispelAll" && (d.ID != 4172 || d.RawPower != "0") {
		params[&w.power] = d.RawPower
	}
	if d.RawInitial != "" {
		params[&w.initial] = d.RawInitial
	}
	if d.RawCool != "" {
		params[&w.cool] = d.RawCool
	}
	if spec.instant == "FatalBlow" {
		w.blow, err = d.scalar(d.Blow)
		if err != nil {
			return nil, err
		}
	}
	for dest, raw := range params {
		v, err := d.scalar(raw)
		if err != nil || v != math.Trunc(v) || v > math.MaxInt32 {
			return nil, fmt.Errorf("invalid field %q", raw)
		}
		*dest = int32(v)
	}
	if spec.group == "" {
		return w, nil
	}
	secs, err := strconv.ParseInt(d.Lifetime, 10, 32)
	if err != nil || secs <= 0 {
		return nil, fmt.Errorf("invalid duration")
	}
	if stat := map[string]string{"PD_DOWN": "pDef", "MD_DOWN": "mDef", "PA_DOWN": "pAtk", "ATTACK_TIME_UP": "pAtkSpd", "SPEED_DOWN": "runSpd"}[d.Group]; stat != "" {
		name := "Debuff"
		if d.ID == 4183 {
			name = "Buff"
		}
		if len(d.Effects) != i+1 || d.Effects[i].Name != name || len(d.Effects[i].Mul) != 1 || d.Effects[i].Mul[0].Stat != stat {
			return nil, fmt.Errorf("expected %s %s", name, stat)
		}
		value, e := d.scalar(d.Effects[i].Mul[0].Raw)
		if e != nil || value > 1 {
			return nil, fmt.Errorf("invalid %s multiplier", stat)
		}
		w.curse = &npcCurse{group: d.Group, priority: priority, life: time.Duration(secs) * time.Second, value: value}
		return w, nil
	}
	if d.Group == "SLEEP" && d.Wake != "true" {
		return nil, fmt.Errorf("expected wake on damage")
	}
	if control := map[string]string{"SLEEP": "Sleep", "STUN": "Stun", "PARALYZE": "Paralyze", "ROOT_MAGICALLY": "Root"}[spec.group]; control != "" {
		if len(d.Effects) != i+1 || d.Effects[i].Name != control {
			return nil, fmt.Errorf("expected %s", control)
		}
		w.curse = &npcCurse{group: d.Group, priority: priority, life: time.Duration(secs) * time.Second, con: spec.property == "CON"}
		return w, nil
	}
	effect := "DamOverTime"
	if d.ID == 4190 {
		effect = "ManaDamOverTime"
	}
	if len(d.Effects) != i+1 || d.Effects[i].Name != effect || d.Effects[i].Ticks <= 0 {
		return nil, fmt.Errorf("expected %s", effect)
	}
	e := d.Effects[i]
	value, err := d.scalar(e.Power)
	if err != nil {
		return nil, err
	}
	w.curse = &npcCurse{group: d.Group, priority: priority, life: time.Duration(secs) * time.Second, period: time.Duration(e.Ticks) * 666 * time.Millisecond, value: value, con: spec.property == "CON"}
	return w, nil
}
