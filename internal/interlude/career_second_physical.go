package interlude

import (
	"fmt"
	"strconv"
	"time"
)

func secondPhysical(id int32) bool { return id == 92 || id == 223 || id == 412 }

func (d skillDefinition) bindSecondPhysical(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected second-class physical skill %d/%d", d.ID, w.rank)
	if d.MagicKind != "" || d.Mode != "A2" || d.TargetKind != "ONE" || d.Debuff != "true" || d.Reagent != "" || len(d.Effects) == 0 || len(d.SelfEffects) != 0 {
		return bad
	}
	d.DisplayLevel = w.rank
	level, err := d.scalar(d.Priority)
	if err != nil || level < 1 || level != float64(int32(level)) {
		return bad
	}
	c := &npcCurse{priority: int32(level), group: d.Group, con: d.Property == "CON"}
	w.curse, w.trait, w.follow = c, d.Trait, d.NextAttack == "true"
	p[&w.activation], p[&w.levelBonus], p[&w.escape] = d.Activation, d.LevelBonus, d.RawEffectRange
	if d.ID != 223 {
		delete(p, &w.power)
		if d.RawPower != "" || d.OverHit != "" {
			return bad
		}
	}
	p[&w.hate] = d.EffectPoints
	if d.ID != 412 {
		p[&w.cool] = d.RawCool
		if !c.con || !w.follow {
			return bad
		}
	}
	switch d.ID {
	case 92:
		if d.Conditions.Using.Kind != "SHIELD" || d.Group != "STUN" || d.Trait != "SHOCK" || d.Lifetime != "9" || level != 1 || len(d.Effects) != 1 || d.Effects[0].Name != "Stun" {
			return bad
		}
		c.life = 9 * time.Second
	case 223:
		if d.Conditions.Using.Kind != "SWORD,DAGGER,DUAL" || d.Group != "BLEEDING" || d.Trait != "BLEED" || d.Lifetime != "20" || d.OverHit != "true" || len(d.Effects) != 2 || d.Effects[0].Name != "PhysicalDamage" || d.Effects[1].Name != "DamOverTime" || d.Effects[1].Ticks != 5 {
			return bad
		}
		w.weapons = []string{"SWORD", "DAGGER", "DUAL"}
		w.overHit = true
		c.life, c.period = 20*time.Second, time.Duration(d.Effects[1].Ticks)*666*time.Millisecond
		c.fractionalDot = true
		c.value, err = d.scalar(d.Effects[1].Power)
	case 412:
		// The XML has affectRange but targetType ONE. There is no splash.
		if d.Conditions.Using.Kind != "" || d.Group != "HIT_DOWN" || d.Lifetime != "30" || d.Property != "MEN" || w.follow || d.RawCool != "" || len(d.Effects) != 1 || d.Effects[0].Name != "Debuff" || d.Effects[0].Sub.Stat != "accCombat" {
			return bad
		}
		c.life = 30 * time.Second
		c.value, err = d.scalar(d.Effects[0].Sub.Raw)
	default:
		return bad
	}
	if err != nil || d.ID != 92 && !finitePositive(c.value) {
		return bad
	}
	return nil
}

// CT0 0.1.27 NPC templates reference two passive BLEED defence lines.
// As in NpcData the last rank of each ID wins. DefenceTrait multiplies
// float factors, except 100% which grants immunity before the chance cap.
func (d *npcData) stingTraitBonus() float64 {
	var resist, greater int
	for _, ref := range d.SkillList {
		if ref.ID != 4284 && ref.ID != 4437 {
			continue
		}
		rank, err := strconv.Atoi(ref.Level)
		if err != nil || rank < 1 || rank > 5 {
			continue
		}
		if ref.ID == 4284 {
			resist = rank
		} else {
			greater = rank
		}
	}
	if greater == 5 {
		return 0
	}
	// #trait_bleed in 04200-04299.xml and 04400-04499.xml.
	def := float32(100+[...]int{0, 10, 20, 30, 40, 50}[resist]) / 100
	def *= float32(100+[...]int{0, 60, 70, 80, 90}[greater]) / 100
	return max(.05, 2-float64(def))
}
