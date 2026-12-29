package interlude

import (
	"fmt"
	"time"
)

func bowStrike(id int32) bool { return id == 343 || id == 354 || id == 369 }

func (d skillDefinition) bindBowStrike(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected archer strike %d", d.ID)
	if d.TargetKind != "ONE" || d.MagicKind != "" || d.Conditions.Using.Kind != "BOW" || d.IgnoreShield != "" || d.NextAttack != "" || d.Reagent != "" || d.Lifetime != "30" || len(d.Effects) == 0 || d.Effects[0].Name != "PhysicalDamage" {
		return bad
	}
	w.weapons = []string{"BOW"}
	p[&w.escape], p[&w.hate] = d.RawEffectRange, d.EffectPoints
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
