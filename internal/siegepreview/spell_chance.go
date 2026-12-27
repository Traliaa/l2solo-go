package siegepreview

import "math"

func skillLevel(level int, levels []int) float64 {
	if level < 1 || level > len(levels) {
		return 0
	}
	return float64(levels[level-1])
}

// Uncharged effects use the same thresholds as charged ones.
func effectChance(s Skill, attack, defence float64, level, target int, resist float64) float64 {
	return chargedChance(s, attack, defence, level, target, resist, Charge{})
}

// HitRules.effectLandChance applies the shot before level correction,
// and the resistance multiplier after clamping the corrected chance.
func chargedChance(s Skill, attack, defence float64, level, target int, resist float64, q Charge) float64 {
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
	if q.Count > 0 {
		mod := 150.
		if q.Blessed {
			mod = 200
		}
		if rate > 10000/(100+mod) {
			rate = 100 - (100-rate)*100/mod
		} else {
			rate *= mod / 100
		}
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

func (e *encounter) lands(c, o *combatant, s Skill, q Charge) bool {
	if s.BaseChance <= 0 {
		return true
	} // pre-resolved effects in unit scenarios
	resist, ok := o.Resist[s.Effect]
	if !ok {
		resist = 1
	}
	chance := chargedChance(s, c.MAtk*c.factor("empower"), o.mDef(), c.member.Level, max(o.member.Level, o.NPCLevel), resist, q)
	// Keep the preview reproducible across retries and database reconnects.
	return e.world.roll()*100 < chance
}
