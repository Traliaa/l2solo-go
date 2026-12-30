package interlude

import (
	"fmt"
	"time"
)

func bowStrike(id int32) bool { return id == 19 || id == 101 || id == 343 || id == 354 || id == 369 }

func (d skillDefinition) bindBowStrike(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected archer strike %d", d.ID)
	if d.TargetKind != "ONE" || d.MagicKind != "" || d.Conditions.Using.Kind != "BOW" || d.IgnoreShield != "" || d.NextAttack != "" || d.Reagent != "" || len(d.Effects) == 0 || d.Effects[0].Name != "PhysicalDamage" {
		return bad
	}
	w.weapons = []string{"BOW"}
	p[&w.escape], p[&w.hate] = d.RawEffectRange, d.EffectPoints
	if d.ID == 19 || d.ID == 101 {
		if d.OverHit != "true" || len(d.SelfEffects) != 0 {
			return bad
		}
		p[&w.cool] = d.RawCool
		w.overHit = true
		if d.ID == 19 {
			if d.Mode != "A1" || len(d.Effects) != 1 || d.BaseCritRate != "20" || d.Group != "" || d.Lifetime != "" {
				return bad
			}
			p[&w.physicalCrit] = d.BaseCritRate
			return nil
		}
		if d.Mode != "A2" || d.Debuff != "true" || d.Group != "STUN" || d.Priority != "1" || d.Lifetime != "9" || d.Trait != "SHOCK" || d.Property != "CON" || d.Activation != "50" || d.LevelBonus != "1" || len(d.Effects) != 3 || d.Effects[1].Name != "Stun" || d.Effects[2].Name != "TargetCancel" || d.Effects[2].Chance != "40" {
			return bad
		}
		w.curse = &npcCurse{group: d.Group, priority: 1, life: 9 * time.Second, con: true}
		w.trait = d.Trait
		p[&w.activation], p[&w.levelBonus], p[&w.cancelRate] = d.Activation, d.LevelBonus, d.Effects[2].Chance
		return nil
	}
	if d.Lifetime != "30" {
		return bad
	}
	if d.ID == 354 {
		if d.Mode != "A2" || d.Debuff != "true" || d.Group != "SPEED_DOWN" || d.Priority != "3" || d.Property != "MEN" || len(d.Effects) != 2 || d.Effects[1].Name != "Debuff" || len(d.Effects[1].Mul) != 1 || d.Effects[1].Mul[0].Stat != "runSpd" || d.Effects[1].Mul[0].Raw != "0.5" || len(d.SelfEffects) > 0 {
			return bad
		}
		w.curse = &npcCurse{group: d.Group, priority: 3, life: 30 * time.Second, value: .5}
		p[&w.activation], p[&w.levelBonus], p[&w.physicalCrit] = d.Activation, d.LevelBonus, d.BaseCritRate
		return nil
	}
	if d.Mode != "A3" || d.Group != "SPEED_UP_SPECIAL" || d.Priority != "2" || d.OverHit != "true" || len(d.Effects) != 1 || len(d.SelfEffects) != 1 {
		return bad
	}
	e := d.SelfEffects[0]
	if e.Name != "Buff" || len(e.Add) != 1 || e.Add[0].Stat != "rEvas" || e.Add[0].Value != "6" {
		return bad
	}
	w.overHit = true
	return nil
}
func (w *attackSkill) evadeEffect(now time.Time) herbEffect {
	const life = 30 * time.Second
	return herbEffect{id: w.id, level: w.rank, group: "SPEED_UP_SPECIAL", priority: 2, stat: "rEvas", amount: 6, duration: life, until: now.Add(life)}
}
func (s *play) evadeShot(now time.Time, w *attackSkill) error {
	if !s.applyModifier(now, w.evadeEffect(now)) {
		return nil
	}
	s.publishPeer()
	return s.send(s.effects(now), s.info())
}
