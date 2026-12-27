package siegepreview

func (o *combatant) monster() bool {
	return o != nil && o.id < 0 && (o.NPCType == "Monster" || o.NPCType == "Boss")
}
func (o *combatant) corpse(at int64) bool {
	return o.monster() && !o.Actor.Alive && o.Actor.OnField && !o.Consumed && o.Actor.DeadAt > 0 && at >= o.Actor.DeadAt && (o.CorpseMS <= 0 || at-o.Actor.DeadAt < o.CorpseMS)
}
func (c *combatant) remember(o *combatant, at int64) {
	if c.BaseClass == 13 && o.monster() && o.present() {
		c.Remembered, c.RememberedAt = o.id, at
	}
}
func (e *encounter) spellReach(c, o *combatant, s Skill) bool {
	if s.Kind != "corpse" {
		return e.reaches(c, o, s)
	}
	return c.BaseClass == 13 && c.Companion == nil && o.corpse(e.at) && c.enemy(o) && distance(c.Actor.Position, o.Actor.Position) <= s.Range && e.geo.Sight(c.Actor.Position, o.Actor.Position, 0)
}
func (e *encounter) necromancy(c *combatant) bool {
	var best Skill
	for _, x := range c.Calls {
		s := x.Spell
		if s.Kind == "corpse" && s.ID > best.ID && c.ready(s, e.at, 0) {
			best = s
		}
	}
	if best.ID == 0 {
		return false
	}
	for _, o := range e.all {
		if !o.corpse(e.at) || !c.enemy(o) {
			continue
		}
		current := o.id == c.Focus && c.FocusUntil >= e.at
		recent := o.id == c.Remembered && c.RememberedAt > 0 && e.at-c.RememberedAt <= 15000 && c.RememberedAt <= o.Actor.DeadAt
		if !current && !recent {
			continue
		}
		if distance(c.Actor.Position, o.Actor.Position) > best.Range {
			return e.move(c, o.Actor.Position, "seek_corpse")
		}
		return e.begin(c, o, best)
	}
	c.remember(e.target(c), e.at)
	return false
}
