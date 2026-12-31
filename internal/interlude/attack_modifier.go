package interlude

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Base ranks only. No enchanted variants or operator duration overrides.
// This describes the effect, not whether a cast lands or replaces another one.
type attackModifier struct {
	shieldScale float64
	spirit      *spiritSpec
	pvpPhysical float64
	group       string
	priority    int32
	duration    time.Duration
	factor      float64
}

func modifierStat(id int32) string {
	if id == 121 {
		return "maxHp"
	}
	if line := secondBoon(id); line.ranks > 0 {
		return line.stat
	}
	if fighterSpirit(id) {
		return "fighterSpirit"
	}
	if detectWeakness(id) {
		return "attackTrait"
	}
	if id == 112 {
		return "bowDefence"
	}
	if id == 297 || id == 1251 {
		return "pAtkSpd"
	}
	if id == 451 {
		return "runSpd"
	}
	if memberBlessing(id) || careerChant(id) {
		return "chant"
	}
	if protection(id) {
		return "protection"
	}
	if seedSpell(id) {
		return [3]string{"firePower", "waterPower", "windPower"}[id-1285]
	}
	if id == 327 || id >= 1325 && id <= 1327 {
		return "noble"
	}
	if id == 1323 {
		return "preserveAbnormal"
	}
	if id == 1243 {
		return "rShld"
	}
	if id == 1304 {
		return "sDef"
	}
	if id == 1010 || id == 1040 || id == 91 {
		return "pDef"
	}
	return "pAtk"
}

func (d skillDefinition) attackModifier(rank int32) (*attackModifier, error) {
	kind, group := "Buff", "PA_UP"
	switch d.ID {
	case 1010, 1040, 91:
		group = "PD_UP"
	case 1243:
		group = "SHIELD_PROB_UP"
	case 1304:
		group = "SHIELD_DEFENCE_UP"
	case 1068, 77, 1007:
	case 1164:
		kind, group = "Debuff", "PA_DOWN"
	default:
		line := secondBoon(d.ID)
		if line.ranks == 0 {
			return nil, nil
		}
		if d.Ranks != strconv.Itoa(int(line.ranks)) {
			return nil, fmt.Errorf("skill %d: unexpected rank count", d.ID)
		}
		group = line.group
	}
	invalid := func(field string) error { return fmt.Errorf("skill %d rank %d: invalid %s", d.ID, rank, field) }
	levels, err := strconv.ParseInt(d.Ranks, 10, 32)
	if err != nil || rank < 1 || int64(rank) > levels {
		return nil, invalid("rank")
	}
	seen := make(map[string]bool, len(d.Tables))
	for _, table := range d.Tables {
		if table.Name == "" || seen[table.Name] {
			return nil, invalid("table name")
		}
		seen[table.Name] = true
	}
	debuff := strings.TrimSpace(d.Debuff)
	if debuff == "" {
		debuff = "false"
	}
	if d.Mode != "A2" || strings.TrimSpace(d.Group) != group || debuff != strconv.FormatBool(kind == "Debuff") {
		return nil, invalid("abnormal type")
	}
	if len(d.Effects) != 1 || d.Effects[0].Name != kind {
		return nil, invalid("effect")
	}
	e := &d.Effects[0]
	stat := modifierStat(d.ID)
	var raw string
	switch stat {
	case "absorbDam", "rEvas", "accCombat", "waterRes", "windRes", "fireRes":
		if len(e.Mul) != 0 || e.Add.Stat != stat || e.Add.Using.Kind != "" || e.Add.Nested != "" {
			return nil, invalid("additive stat")
		}
		raw = e.Add.Value
	default:
		if len(e.Mul) != 1 || e.Mul[0].Stat != stat || e.Add.Stat != "" {
			return nil, invalid("multiplicative stat")
		}
		raw = e.Mul[0].Raw
	}
	// scalar uses DisplayLevel as the table index. Use a copy so display aliases
	// cannot change the gameplay rank or mutate the shared definition.
	d.DisplayLevel = rank
	factor, err := d.scalar(strings.TrimSpace(raw))
	if err != nil {
		return nil, invalid(stat + " value")
	}
	priority, err := d.scalar(strings.TrimSpace(d.Priority))
	if err != nil || math.Trunc(priority) != priority {
		return nil, invalid("abnormal level")
	}
	seconds, err := d.scalar(strings.TrimSpace(d.Lifetime))
	if err != nil || math.Trunc(seconds) != seconds {
		return nil, invalid("abnormal time")
	}
	return &attackModifier{group: group, priority: int32(priority), duration: time.Duration(seconds) * time.Second, factor: factor}, nil
}

// Several starting classes can reference the same skill. Check its full rank
// table once, including ranks beyond the starting class.
func (r roster) checkAttackModifiers() (int, error) {
	seen := map[int32]bool{}
	count := 0
	for _, cls := range r {
		for _, s := range cls.training {
			d := s.Def
			if d.Modifier == nil || seen[d.ID] {
				continue
			}
			seen[d.ID] = true
			n, err := strconv.ParseUint(d.Ranks, 10, 8)
			if err != nil || n == 0 {
				return 0, fmt.Errorf("skill %d: invalid rank count", d.ID)
			}
			for rank := int32(1); rank <= int32(n); rank++ {
				if _, err := d.attackModifier(rank); err != nil {
					return 0, err
				}
				count++
			}
		}
	}
	return count, nil
}
