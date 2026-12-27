package siegepreview

import "math"

// Force and Sonic charges are independent of item charges. A stack expires
// ten minutes after its first charge, even across a snapshot reload.
type Combo struct {
	Count int
	Until int64
}

func (x *Combo) gain(at int64, limit int) {
	if x.Count >= limit {
		return
	}
	if x.Count == 0 {
		x.Until = at + 600000
	}
	x.Count++
}
func (x *Combo) consume(required int) int {
	n := x.Count
	if n < required {
		return 0
	}
	x.Count -= required
	if x.Count == 0 {
		x.Until = 0
	}
	return n
}
func (s Skill) required() int {
	switch s.ID {
	case 6, 7, 9, 17, 35, 54:
		return 1
	case 5, 284:
		return 2
	case 261:
		return 3
	}
	return 0
}
func (s Skill) compatible(kind string) bool {
	switch s.ID {
	case 5, 261, 345:
		return kind == "Weapon.Dual"
	case 6, 7, 8, 9:
		return kind == "Weapon.Dual" || kind == "Weapon.Sword" || kind == "Weapon.Blunt"
	case 17, 35, 50, 54, 284, 346:
		return kind == "Weapon.DualFist"
	}
	return true
}
func (s Skill) comboFactor(n int) float64 {
	if s.required() == 0 {
		return 1
	}
	return .8 + .201*float64(n)
}

// BotCombatUtility.chargePlanAgainst compares a whole affordable sequence
// with the best attack available now. Only the next action is committed.
func (e *encounter) prepareCombo(c, o *combatant, readyScore, baseline float64, priced bool) bool {
	var focus Skill
	best := readyScore
	keep := reserve(c.role(), o.id > 0)
	for _, prep := range c.Skills {
		if prep.Kind != "focus" || !c.ready(prep, e.at, keep) {
			continue
		}
		for _, s := range c.Skills {
			need := s.required()
			casts := need - c.Combo.Count
			if casts <= 0 || need > min(7, prep.Level) || !c.ready(s, e.at, keep) || !e.reaches(c, o, s) || e.reserved(c, o, s) || len(e.victims(c, o, s)) == 0 {
				continue
			}
			cost := int64(casts) * c.jewels().cost(prep.Cost)
			total := c.jewels().cost(s.Cost) + cost
			if total > c.MP || float64(c.MP-total)/float64(c.MaxMP) < keep {
				continue
			}
			if priced {
				raw := e.rawDamage(c, o, s, Charge{}) * s.comboFactor(need)
				time := c.castTime(s, Charge{}) + float64(casts)*c.castTime(prep, Charge{}) + c.restCost(total)
				if math.Min(float64(o.HP), raw)/max(1, time) <= baseline {
					continue
				}
			}
			score := c.comboScore(s, need) - 25*float64(casts) - 1.5*float64(cost)
			if score > best {
				best = score
				focus = prep
			}
		}
	}
	return focus.ID != 0 && e.begin(c, c, focus)
}

func (c *combatant) restCost(mp int64) float64 {
	if !c.restsForMP() || c.SeatedMPPerSecond <= 0 || c.MaxMP <= 0 {
		return 0
	}
	return (1 - float64(c.MP)/float64(c.MaxMP)) * 1000 * float64(mp) / c.SeatedMPPerSecond
}
