package siegepreview

// HealingPotionStock.selectPotion and C4ItemSkills (L2Solo a09aef1).
// Skills 2031, 2032 and 2037 share the same duration, not a reuse key.
type healingBottle struct {
	item, skill int
	hp          int64
}

var gradualBottles = [...]healingBottle{
	{1060, 2031, 112}, {727, 2032, 336}, {1061, 2032, 336}, {1539, 2037, 700},
}

func (c *combatant) bottle(pvp bool, at int64) healingBottle {
	if c.Bag == nil || !c.present() || c.Casting != nil || c.disabled() || c.Actor.Busy || c.Actor.CastingSeal != 0 || c.Raising != 0 {
		return healingBottle{}
	}
	ratio := float64(c.HP) / float64(c.MaxHP)
	line, quick := .35, .12
	if pvp {
		line, quick = .65, .25
	} else if c.restsForMP() {
		line = .25
	}
	if ratio > line {
		return healingBottle{}
	}
	active := false
	for _, s := range c.Effects {
		if s.Skill.Kind == "potion_hot" && s.Until > at {
			active = true
			break
		}
	}
	if ratio <= quick && (!active || pvp) && c.Bag.Items[1540] > 0 {
		return healingBottle{1540, 2038, 435}
	}
	if active {
		return healingBottle{}
	}
	var choice healingBottle
	for _, b := range gradualBottles {
		if c.Bag.Items[b.item] <= 0 {
			continue
		}
		choice = b
		if float64(c.HP+b.hp) >= .65*float64(c.MaxHP) {
			break
		}
	}
	if c.Reuse[choice.skill] > at {
		return healingBottle{}
	}
	return choice
}

// Called on a live threat before retreat. Drinking is an action, independent
// of the weapon cooldown. Persist periodic healing in the usual effect list.
func (e *encounter) drink(c, o *combatant) bool {
	if o == nil || !o.present() || !c.enemy(o) {
		return false
	}
	b := c.bottle(o.id > 0, e.at)
	if b.item == 0 {
		return false
	}
	c.Bag.Items[b.item]--
	if b.item == 1540 {
		c.HP += min(c.MaxHP-c.HP, b.hp)
	} else {
		if c.Reuse == nil {
			c.Reuse = map[int]int64{}
		}
		c.Reuse[b.skill] = e.at + 9000
		c.Effects = append(c.Effects, Status{Source: c.id, Tick: e.at + 2000, Period: 2000, Until: e.at + 14000, Skill: Skill{ID: b.skill, Kind: "potion_hot", Power: b.hp / 7, Undispellable: true}})
	}
	e.log("potion", c, c, int64(b.item))
	return true
}
