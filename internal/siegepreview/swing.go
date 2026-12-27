package siegepreview

import "math"

func breakChance(damage int64, men int, cancel float64) float64 {
	return min(99, max(1, 15+math.Sqrt(13*float64(max(0, damage)))-(baseMod(25, men, 1.28, .010330633552)*100-100)+cancel))
}
func (e *encounter) interrupt(c, o *combatant, damage int64) {
	cast := o.Casting
	if cast == nil || cast.Skill.Physical || damage <= 0 {
		return
	}
	cancel := 0.
	for _, a := range o.Effects {
		if a.Until <= e.at {
			continue
		}
		switch a.Skill.ID {
		case 276:
			cancel -= 40
		case 1078:
			cancel += skillLevel(a.Skill.Level, []int{-18, -25, -36, -42, -48, -53})
		}
	}
	if e.world.roll()*100 >= breakChance(damage, o.MEN, cancel) {
		return
	}
	o.Casting = nil
	e.log("interrupt", c, o, int64(cast.Skill.ID))
}

// Attack.resolveMeleeTargets includes the primary in the target cap.
// One loaded soulshot affects the swing, including secondary hits.
func (e *encounter) swing(c, main *combatant, hits []blow) []blow {
	targets := []*combatant{main}
	if c.Weapon.Kind == "Weapon.Pole" {
		capHits := 4 + c.PoleBonus
		for _, o := range e.all {
			if len(targets) >= capHits {
				break
			}
			if o == main || !o.present() || !c.enemy(o) || o.protected() {
				continue
			}
			from, to := c.Actor.Position, o.Actor.Position
			if math.Abs(from.Z-to.Z) > 650 || distance(from, to) > c.Reach || angle(o, c) > 60 || !e.geo.Sight(from, to, 0) {
				continue
			}
			targets = append(targets, o)
		}
	}
	q := c.charge(false)
	multiplier := .85
	landed := false
	for i, o := range targets {
		n := e.physical(c, o, Skill{Physical: true}, q)
		if n > 0 {
			landed = true
		}
		if i > 0 {
			n = int64(math.Floor(float64(n) * multiplier))
			multiplier /= 1.15
			if n > 0 {
				e.log("pole_secondary", c, o, n)
			}
		}
		if n > 0 {
			hits = append(hits, blow{c, o, n})
		}
	}
	if landed {
		e.spend(c, q)
	}
	return hits
}
