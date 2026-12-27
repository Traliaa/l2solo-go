package siegepreview

import "math"

// Ground rays use the walk layer. Air rays keep both endpoints at their actual Z.
func (e *encounter) visible(c, o *combatant) bool {
	if !e.zoneAccess(c, o) {
		return false
	}
	a, b := c.Actor.Position, o.Actor.Position
	if c.Wyvern == nil && o.Wyvern == nil {
		return e.geo.Visible(a, b)
	}
	if !validAir(a) || !validAir(b) || e.world.Layout.Blocks(&e.world.Battle, a, b, 0) {
		return false
	}
	steps := max(1, int(math.Ceil(math.Hypot(a.X-b.X, a.Y-b.Y)/8)))
	for i := 0; i <= steps; i++ {
		p := lerpAir(a, b, float64(i)/float64(steps))
		floor, ok := airGround(e.geo, p)
		if !ok || !validAir(floor) || p.Z < floor.Z {
			return false
		}
	}
	return true
}

// L2Solo permits spells while mounted. No CT0 wyvern attack template is
// manufactured here. The rider uses its own learned magic, weapon and charges.
func (e *encounter) airCombat(c *combatant) {
	if c.ReadyAt > e.at || c.disabled() || c.Raising != 0 {
		return
	}
	o := e.target(c)
	if o == nil {
		return
	}
	c.Focus, c.FocusUntil = o.id, e.at+4000
	var best Skill
	score := math.Inf(-1)
	for _, s := range c.Skills {
		if s.Kind != "damage" || s.Physical || s.Aura || !c.ready(s, e.at, reserve(c.role(), o.id > 0)) || !e.reaches(c, o, s) || len(e.victims(c, o, s)) == 0 {
			continue
		}
		if raw := e.rawDamage(c, o, s, Charge{}); raw > 0 {
			if rate := c.damageRate(o, s, raw); rate > score {
				best, score = s, rate
			}
		}
	}
	if best.ID > 0 && e.begin(c, o, best) {
		return
	}
	if c.attackPower() <= 0 || distance(c.Actor.Position, o.Actor.Position) > c.Reach {
		return
	}
	c.face(o.Actor.Position)
	hits := e.swing(c, o, nil)
	c.ReadyAt = e.at + max(1, int64(float64(c.Cooldown)/c.factor("dance_of_fury", "haste", "decrease_atk_spd")))
	for _, h := range hits {
		e.melee(h)
	}
}
