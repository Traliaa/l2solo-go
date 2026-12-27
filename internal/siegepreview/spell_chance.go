package siegepreview

import "math"

func skillLevel(level int, levels []int) float64 {
	if level < 1 || level > len(levels) {
		return 0
	}
	return float64(levels[level-1])
}

// HitRules.effectLandChance and Formulas.calcSkillEffectSuccessRate without
// shots. The resistance multiplier is applied after clamping the base chance.
func effectChance(s Skill, attack, defence float64, level, target int, resist float64) float64 {
	adjusted := func(n int) float64 {
		if n >= 70 {
			return float64(70 + 2*(n-69))
		}
		return float64(max(1, n))
	}
	rate := s.BaseChance
	if !s.Physical {
		rate *= math.Pow(max(0., attack)/max(1., defence), .2)
	}
	attacker := adjusted(level)
	if s.MagicLevel != 0 {
		attacker = (attacker + s.MagicLevel) / 2
	}
	delta := attacker - adjusted(target)
	modifier := 1 + (delta+3)/75
	if delta < -3 {
		modifier = 1 + delta/20
		if delta <= -20 {
			modifier = .05
		}
	}
	return max(1., min(99., rate*math.Abs(modifier))) * max(0., resist)
}

func (e *encounter) lands(c, o *combatant, s Skill) bool {
	if s.BaseChance <= 0 {
		return true
	} // pre-resolved effects in unit scenarios
	resist, ok := o.Resist[s.Effect]
	if !ok {
		resist = 1
	}
	chance := effectChance(s, c.MAtk*c.factor("empower"), o.MDef, c.member.Level, max(o.member.Level, o.NPCLevel), resist)
	// Keep the preview reproducible across retries and database reconnects.
	e.world.SpellSeed = e.world.SpellSeed*1664525 + 1013904223
	return float64(e.world.SpellSeed)/4294967296*100 < chance
}
