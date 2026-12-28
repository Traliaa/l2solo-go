package siegepreview

// The siege supplies a personality snapshot. Missing traits use the
// neutral midpoint, distinct from an explicitly cautious or reckless bot.
type Temperament struct{ Caution, Resilience, Aggression float64 }
type Escape struct {
	Checked, Fleeing bool
	Retry, Replan    int64
	Destination      *Point
}

func (t *Temperament) retreatPolicy() (float64, float64) {
	if t == nil {
		t = &Temperament{.5, .5, .5}
	}
	clamp := func(x float64) float64 { return min(1, max(0, x)) }
	a := clamp(t.Aggression)
	mult := 2 / (1 + 2*a)
	if a > .5 {
		mult = 1 - (a-.5)*.8
	}
	return min(.6, max(.1, .15*mult)), clamp((.15 + .45*clamp(t.Caution) + .25*(1-clamp(t.Resilience))) * mult)
}

// Build reverse links in encounter order. Keep the live checks below:
// an earlier actor may retreat and clear its focus during this pass.
func (e *encounter) threats() map[int64][]*combatant {
	byTarget := map[int64][]*combatant{}
	incoming := map[int64][]int64{}
	for _, c := range e.all {
		if c.id > 0 && c.recent(e.at, 15000) {
			incoming[c.Aggressor] = append(incoming[c.Aggressor], c.id)
		}
	}
	for _, o := range e.all {
		if !o.present() {
			continue
		}
		if o.Focus > 0 && o.FocusUntil >= e.at {
			byTarget[o.Focus] = append(byTarget[o.Focus], o)
		}
		if o.LastVictim > 0 && e.at-o.LastStrike <= 15000 {
			byTarget[o.LastVictim] = append(byTarget[o.LastVictim], o)
		}
		for _, id := range incoming[o.id] {
			byTarget[id] = append(byTarget[id], o)
		}
	}
	return byTarget
}

// Use the nearest active aggressor. One critical check per encounter,
// not one random roll per tick or per attacker.
func (e *encounter) pressure(c *combatant, candidates []*combatant) *combatant {
	var closest *combatant
	d := 1800.
	for _, o := range candidates {
		if !o.present() || !c.enemy(o) {
			continue
		}
		threat := o.Focus == c.id && o.FocusUntil >= e.at || c.Aggressor == o.id && c.recent(e.at, 15000) || o.LastVictim == c.id && e.at-o.LastStrike <= 15000
		if !threat {
			continue
		}
		if gap := distance(c.Actor.Position, o.Actor.Position); gap < d {
			closest = o
			d = gap
		}
	}
	return closest
}
func (e *encounter) defend(c *combatant) bool {
	if c.ReadyAt > e.at {
		return false
	}
	for _, s := range c.Skills {
		if s.Kind != "self" || !c.ready(s, e.at, 0) || !c.needs(s, e.at) {
			continue
		}
		if s.ID != 86 && float64(c.HP)/float64(c.MaxHP) > .3 {
			continue
		}
		if e.begin(c, c, s) {
			return true
		}
	}
	return false
}
func (e *encounter) survive() {
	threats := e.threats()
	for _, c := range e.all {
		if c.id <= 0 || !c.present() || c.Actor.Busy || c.Actor.CastingSeal != 0 || c.Raising != 0 || e.used[c.id] {
			continue
		}
		o := e.pressure(c, threats[c.id])
		if o == nil {
			c.Escape = Escape{}
			continue
		}
		if e.drink(c, o) {
			continue
		}
		x := &c.Escape
		hp := float64(c.HP) / float64(c.MaxHP)
		if o.id < 0 {
			x.Fleeing = hp < .30
		} else if !x.Checked && !x.Fleeing {
			line, chance := c.Temperament.retreatPolicy()
			if hp <= line {
				x.Checked = true
				x.Fleeing = e.world.roll() < chance
			}
		}
		if !x.Fleeing {
			e.defend(c)
			continue
		}
		c.Focus = 0
		c.FocusUntil = 0
		c.Retreat = nil
		if !o.disabled() && c.ReadyAt <= e.at {
			for _, s := range c.Skills {
				if s.Kind == "control" && !s.Aura && s.Effect != "silence" && c.ready(s, e.at, 0) && e.canDebuff(c, o, nil, s) && e.begin(c, o, s) {
					break
				}
			}
		}
		if e.used[c.id] {
			continue
		}
		if c.rooted() {
			e.defend(c)
			e.used[c.id] = true
			continue
		}
		if x.Destination != nil && e.at < x.Replan && planar(c.Actor.Position, *x.Destination) > 2 && planar(*x.Destination, o.Actor.Position) > planar(c.Actor.Position, o.Actor.Position) {
			if _, ok := e.waypoint(c, *x.Destination); ok && e.move(c, *x.Destination, "escape") {
				continue
			}
		}
		x.Destination = nil
		if e.at >= x.Retry {
			x.Retry = e.at + 1000
			if dest, ok := e.retreatPoint(c, o, nil, 900); ok && e.move(c, dest, "escape") {
				x.Destination = &dest
				x.Replan = e.at + 4000
				continue
			}
		}
		// A blocked retreat must never walk through a gate or start a pursuit.
		e.defend(c)
		e.used[c.id] = true
	}
}

type elementalSource struct {
	actor *combatant
	keys  []string
}

// Learned skills are fixed within the encounter. Positions, hostility,
// life state and line of sight still belong to the individual decision.
func (e *encounter) elementalRoster() []elementalSource {
	if e.elementalSources == nil {
		e.elementalSources = []elementalSource{}
		for _, o := range e.all {
			var keys []string
			for _, s := range o.Skills {
				if s.Kind == "damage" {
					if k := element(s.ID); k != "" {
						keys = append(keys, k)
					}
				}
			}
			if len(keys) > 0 {
				e.elementalSources = append(e.elementalSources, elementalSource{o, keys})
			}
		}
	}
	return e.elementalSources
}

func (e *encounter) incoming(c *combatant) map[string]bool {
	if c.dangers != nil {
		return c.dangers
	}
	c.dangers = map[string]bool{}
	for _, src := range e.elementalRoster() {
		o := src.actor
		if !c.enemy(o) || !o.present() {
			continue
		}
		for _, key := range src.keys {
			if c.dangers[key] {
				continue
			}
			if distance(c.Actor.Position, o.Actor.Position) <= 950 && e.geo.Visible(c.Actor.Position, o.Actor.Position) {
				for _, k := range src.keys {
					c.dangers[k] = true
				}
				c.dangers["elemental"] = true
			}
			break
		}
	}
	return c.dangers
}

func (e *encounter) tryDispel(c, o *combatant) bool {
	for _, s := range c.Skills {
		if s.Kind != "dispel" || !c.ready(s, e.at, reserve(c.role(), o.id > 0)) || !e.canDebuff(c, o, o, s) {
			continue
		}
		for _, a := range o.Effects {
			if s.removes(a.Skill) {
				return e.begin(c, o, s)
			}
		}
	}
	return false
}
