package interlude

import (
	"fmt"
	"time"
)

// CT0 0.1.27 support spells. Validate every operation before a trainer can
// offer a rank. The receiving session applies the buff by its original ID.
func protection(id int32) bool { return id >= 1352 && id <= 1354 }
func protectionGroup(id int32) string {
	return [...]string{"MD_UP_ATTR", "RESIST_HOLY_UNHOLY", "RESIST_DEBUFF_DISPEL"}[id-1352]
}
func (d skillDefinition) bindProtection(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("invalid protection %d", d.ID)
	if d.spirit == nil || w.rank != 1 || d.Ranks != "1" || d.Mode != "A2" || d.MagicKind != "1" || d.TargetKind != "ONE" || d.Group != protectionGroup(d.ID) || d.Priority != "3" || d.Lifetime != "1200" || len(d.Effects) != 1 || d.Effects[0].Name != "Buff" || d.Debuff == "true" || len(d.spirit.Mul) != 0 {
		return bad
	}
	ops := d.spirit.Add
	var want []string
	switch d.ID {
	case 1352:
		want = []string{"waterRes=20", "fireRes=30", "windRes=20", "earthRes=20"}
	case 1353:
		want = []string{"darkRes=30", "holyRes=30"}
	case 1354:
		ops = d.spirit.Sub
		want = []string{"cancelVuln=30", "debuffVuln=20"}
	}
	if len(ops) != len(want) || len(ops) != len(d.spirit.Add)+len(d.spirit.Sub) {
		return bad
	}
	for i, op := range ops {
		if op.Stat+"="+op.Raw != want[i] || len(op.And) != 0 || op.Using.Kind != "" {
			return bad
		}
	}
	delete(p, &w.power)
	p[&w.initial] = d.RawInitial
	p[&w.escape] = d.RawEffectRange
	w.modifier = &attackModifier{group: d.Group, duration: 1200 * time.Second, priority: 3, factor: 1}
	return nil
}

func (r professionTraits) debuffFactor() float64 {
	if r.immune {
		return 0
	}
	v := float64(1 + r.debuff)
	if r.prophecy {
		v *= .9
	}
	if r.victory {
		v *= .8
	}
	return 1 + v/100
}

type elements [6]int32

// CT0 element order is fire, water, wind. Each ward occupies a separate slot.
func elementalWard(element int32) int32 {
	switch element {
	case 0:
		return 1191
	case 1:
		return 1182
	case 2:
		return 1189
	}
	return 0
}

func (s *play) servitorElementFactor(a elements, w *attackSkill, now time.Time) float64 {
	element, power := a.attack(w)
	res := s.servitorBonus(elementalWard(element), now, 0)
	return attributeFactor(float64(power) - res)
}

func (t *template) applyProtections(fireMultiplier float64, wards elements) {
	r := &t.traits
	r.resistance = t.baseRes
	r.resistance[0] = t.baseFireRes
	for i, v := range wards {
		r.resistance[i] += v
	}
	for i := range int32(3) {
		r.resistance[i] += int32(t.boosts[elementalWard(i)].amount)
	}
	if t.boosts[1352].id == 1352 {
		for i, v := range [...]int32{30, 20, 20, 20} {
			r.resistance[i] += v
		}
	}
	if t.boosts[1353].id == 1353 {
		r.resistance[4] += 30
		r.resistance[5] += 30
	}
	r.immune = t.boosts[1411].id == 1411
	r.debuff = 0
	if wardChant(t.boosts) {
		r.debuff = -20
	}
	if t.boosts[341].id == 341 {
		r.debuff -= 30
	}
	if t.boosts[342].id == 342 {
		r.debuff += 30
	}
	r.fireRes = int32(float64(r.resistance[0]) * fireMultiplier)
	r.resistance[0] = r.fireRes
	r.power = t.basePower
	r.power[0] += r.fire
	for i := range 3 {
		r.power[i] += int32(t.boosts[int32(i)+1285].amount)
	}
}

// CreatureStat.getAttackElement picks the first maximum strictly above
// zero. Explicit skill elements override this choice, even with no power.
func (a elements) attack(w *attackSkill) (int32, int32) {
	if w != nil && w.element >= 0 && w.element < 6 {
		return w.element, a[w.element] + w.elementPower
	}
	id, power := int32(-1), int32(0)
	for i, v := range a {
		if v > power {
			id, power = int32(i), v
		}
	}
	return id, power
}
func (r professionTraits) resistanceTo(id int32) int32 {
	if id == 0 {
		return r.fireRes
	}
	if id < 0 || id >= 6 {
		return 0
	}
	return r.resistance[id]
}
func (r professionTraits) elementFactor(a elements, w *attackSkill) float64 {
	id, power := a.attack(w)
	return attributeFactor(float64(power - r.resistanceTo(id)))
}

func (d *npcData) attackPowers() elements {
	var a elements
	for i, k := range [...]string{"FIRE", "WATER", "WIND", "EARTH", "HOLY", "DARK"} {
		if k == d.Stats.Attribute.Kind {
			a[i] = d.Stats.Attribute.Value
			break
		}
	}
	return a
}

// Formulas.calcWeaponTraitBonus uses the original attacker's weapon and
// the defender's traits. DefenceTrait multiplies in single precision.
func (t template) weaponFactor(kind string) float64 {
	switch kind {
	case "DAGGER", "DUALDAGGER":
		if t.chainMail {
			return 2 - float64(float32(1.06))
		}
	case "BOW":
		return bowDefenceFactor(t.boosts[112].amount, siegeGuard(t.boosts))
	}
	return 1
}
func bowDefenceFactor(deflect float64, siege bool) float64 {
	defence := max(float32(1), float32(deflect))
	if siege {
		defence *= 1.8
	}
	return bowResistance(float64(defence) - 1).multiplier()
}

func (t template) counterBonus(kind string, a elements, w *attackSkill) float64 {
	return t.weaponFactor(kind) * t.professionResistance(w.trait) * t.traits.elementFactor(a, w)
}
