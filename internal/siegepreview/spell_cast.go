package siegepreview

import (
	"math"
	"slices"
)

func (e *encounter) begin(c, o *combatant, s Skill) bool {
	if c.Casting != nil || !c.present() || !c.ready(s, e.at, 0) || !e.reaches(c, o, s) {
		return false
	}
	if c.Reuse == nil {
		c.Reuse = map[int]int64{}
	}
	duration := s.CastMS
	if !s.Physical {
		duration = int64(math.Ceil(float64(duration) / c.factor("acumen", "dance_of_concentration")))
	}
	c.MP -= s.Cost
	c.HP -= s.HP
	c.Reuse[s.ID] = e.at + s.ReuseMS
	c.Casting = &SpellCast{Skill: s, Target: o.id, Due: e.at + duration, Takeover: e.world.Battle.Takeover}
	if s.Kind == "control" || s.Kind == "debuff" {
		if o.ControlClaims == nil {
			o.ControlClaims = map[string]int64{}
		}
		o.ControlClaims[s.Effect] = e.at + 8000
	}
	e.log("cast", c, o, int64(s.ID))
	return true
}

func (e *encounter) status(c, o *combatant, s Skill) {
	if !o.needs(s, e.at) {
		return
	}
	o.Effects = slices.DeleteFunc(o.Effects, func(a Status) bool { return s.similar(a.Skill) })
	o.Effects = append(o.Effects, Status{Skill: s, Until: e.at + s.Duration})
	e.log(s.Kind, c, o, int64(s.ID))
	if o.disabled() || o.has("silence") {
		if o.Casting != nil && (!o.Casting.Skill.Physical || o.disabled()) {
			o.Casting = nil
		}
		o.Raising = 0
		o.RaiseDue = 0
		if o.Actor.CastingSeal != 0 {
			o.Actor.CastingSeal = 0
			if cast, ok := e.world.Battle.PendingSeals[o.clan]; ok && cast.Leader == o.id {
				delete(e.world.Battle.PendingSeals, o.clan)
			}
		}
		e.used[o.id] = true
	}
}

func (e *encounter) land(c, o *combatant, s Skill) {
	if !e.reaches(c, o, s) {
		return
	}
	switch s.Kind {
	case "convert", "recharge":
		if !c.party(o) || s.Power <= 0 || o.MaxMP <= o.MP {
			return
		}
		amount := min(s.Power, o.MaxMP-o.MP)
		o.MP += amount
		e.log(s.Kind, c, o, amount)
	case "buff":
		for _, a := range e.all {
			if c.party(a) && (s.Aura || a == o) && e.reaches(c, a, s) && a.useful(s) {
				e.status(c, a, s)
			}
		}
	case "taunt":
		for _, a := range e.all {
			if a.id < 0 && c.enemy(a) && e.reaches(c, a, s) {
				a.Aggressor = c.id
				a.HitAt = e.at
				e.log("taunt", c, a, int64(s.ID))
			}
		}
	case "control", "debuff":
		for _, a := range e.all {
			if !c.enemy(a) || a.disabled() || !e.reaches(c, a, s) {
				continue
			}
			if s.Aura {
				if a.id > 0 {
					continue
				}
			} else if a != o {
				continue
			}
			if !e.lands(c, a, s) {
				e.log("resist", c, a, int64(s.ID))
				continue
			}
			e.status(c, a, s)
		}
	case "damage":
		for _, a := range e.victims(c, o, s) {
			if n := spellDamage(c, a, s); n > 0 {
				e.damage(blow{c, a, n}, "magic")
			}
		}
	}
}

func (e *encounter) magic() {
	for _, c := range e.all {
		c.Effects = slices.DeleteFunc(c.Effects, func(s Status) bool { return s.Until <= e.at })
		if !c.present() {
			c.Casting = nil
			continue
		}
		if c.MaxMP > 0 && c.RegenPerSecond > 0 {
			n := c.RegenRemainder + c.RegenPerSecond*e.elapsed
			c.MP = min(c.MaxMP, c.MP+n/1000)
			c.RegenRemainder = n % 1000
		}
		if c.disabled() {
			e.used[c.id] = true
			c.Casting = nil
		}
	}
	for _, c := range e.all {
		cast := c.Casting
		if cast == nil {
			continue
		}
		e.used[c.id] = true
		if !c.present() || c.Actor.Busy || cast.Takeover != e.world.Battle.Takeover || c.has("silence") && !cast.Skill.Physical {
			c.Casting = nil
			continue
		}
		if e.at < cast.Due {
			continue
		}
		c.Casting = nil
		if o := e.byID[cast.Target]; o != nil {
			e.land(c, o, cast.Skill)
		}
	}
}

func (e *encounter) planMagic() {
	for _, c := range e.all {
		if c.id < 0 || len(c.Skills) == 0 || !c.present() || e.used[c.id] || c.Actor.Busy || c.ReadyAt > e.at || c.Actor.CastingSeal != 0 {
			continue
		}
		if !c.has("silence") && e.supportSkill(c) {
			continue
		}
		e.hostileSkill(c)
	}
}
