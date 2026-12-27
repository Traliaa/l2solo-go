package siegepreview

import "math"

// BotCombatUtility in range with a balanced stance and neutral matchup.
func (c *combatant) comboScore(s Skill, n int) float64 {
	score := 200 + 35*math.Log2(float64(s.Power)*s.comboFactor(n)+1) - 1.5*float64(s.Cost)
	if c.role() == "mage" && !s.Physical {
		score += 170
	}
	if c.role() == "dagger" && s.blow() {
		score += 220
	}
	if c.role() == "archer" && s.Range >= 400 {
		score += 150
	}
	return math.Floor(score + .5)
}

func (c *combatant) damageRate(o *combatant, s Skill, raw float64) float64 {
	rest := c.restCost(c.jewels().cost(s.Cost))
	return min(float64(o.HP), raw) / max(1, c.castTime(s, Charge{})+rest)
}

func (e *encounter) attackSkill(c, main *combatant) bool {
	var best Skill
	bestScore, bestRate := math.Inf(-1), -1.
	priced := main.id < 0 && c.Attack > 0 && main.MDef > 0 && main.Defence > 0
	baseline := 0.
	if priced && c.role() != "mage" && c.role() != "healer" && c.BaseClass != 17 {
		baseline = c.meleeValue(main, e.rawDamage(c, main, Skill{Physical: true}, Charge{})) / float64(max(1, c.Cooldown))
	}
	for _, s := range c.Skills {
		if s.required() > c.Combo.Count || s.Kind != "damage" || s.Physical && c.role() == "mage" || !c.ready(s, e.at, reserve(c.role(), main.id > 0)) || !e.reaches(c, main, s) || e.reserved(c, main, s) {
			continue
		}
		chance := s.landRate(c.profile().DEX, angle(c, main))
		if chance <= 0 {
			continue
		}
		if e.rawDamage(c, main, s, Charge{}) <= 0 || len(e.victims(c, main, s)) == 0 {
			continue
		}
		rate := 0.
		if priced {
			rate = c.damageRate(main, s, e.rawDamage(c, main, s, Charge{})*s.comboFactor(c.Combo.Count)*min(1, chance/100))
			if rate <= baseline {
				continue
			}
		}
		score := c.comboScore(s, c.Combo.Count) + main.elementScore(s)
		if rate > bestRate || rate == bestRate && score > bestScore {
			bestRate, bestScore, best = rate, score, s
		}
	}
	return e.prepareCombo(c, main, bestScore, baseline, priced) || best.ID != 0 && e.begin(c, main, best)
}

func (e *encounter) rawDamage(c, o *combatant, s Skill, q Charge) float64 {
	if s.blow() {
		p := c.profile()
		return 70*(max(1, p.CritDamageMul)*(c.attackPower()*c.factor("might", "curse_weakness")*q.boost()+float64(s.Power))+6.5*p.CritDamageAdd)/max(1, o.pDef()) + p.Spread*.5
	}
	if s.Physical {
		return float64(e.geo.Damage(c.attackPower()*c.factor("might", "curse_weakness")*q.boost(), float64(s.Power), o.pDef()))
	}
	if c.MAtk <= 0 || o.mDef() <= 0 || s.Power <= 0 {
		return 0
	}
	return 91 * math.Sqrt(c.magicAttack()*c.factor("empower")*q.boost()) * float64(s.Power) / o.mDef() * o.modifier(s.ID)
}
