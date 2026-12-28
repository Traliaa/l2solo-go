package siegepreview

import (
	"math"
	"slices"
)

func (e *encounter) begin(c, o *combatant, s Skill) bool {
	if s.required() > c.Combo.Count || c.Casting != nil || !c.present() || !c.ready(s, e.at, 0) || !e.spellReach(c, o, s) {
		return false
	}
	if e.raidBlocked(c, o, true) {
		return false
	}
	if s.Kind == "damage" && o.id < 0 && e.holdStrike(c, o, int64(e.rawDamage(c, o, s, Charge{}))) {
		return false
	}
	if (len(c.Cubics) > 0 || c.BaseClass == 13) && c != o && c.enemy(o) && o.present() {
		c.Focus, c.FocusUntil = o.id, e.at+4000
		c.remember(o, e.at)
	}
	if c.Reuse == nil {
		c.Reuse = map[int]int64{}
	}
	c.face(o.Actor.Position)
	var q Charge
	if !s.Physical || s.Kind == "damage" {
		q = c.charge(!s.Physical)
	}
	e.spend(c, q)
	duration := int64(math.Ceil(c.castTime(s, q)))
	if s.ID == 1148 {
		c.CursedBones--
	}
	c.MP -= c.jewels().cost(s.Cost)
	c.HP -= s.HP
	c.Reuse[s.ID] = e.at + c.jewels().reuse(s.ReuseMS)
	c.Casting = &SpellCast{Charge: q, Skill: s, Target: o.id, Due: e.at + duration, Takeover: e.world.Battle.Takeover}
	if s.Kind == "corpse" {
		c.Casting.CorpseAt = o.Actor.DeadAt
	}
	if s.Kind == "control" || s.Kind == "debuff" || s.Kind == "dispel" {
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

func (e *encounter) land(c, o *combatant, s Skill, q Charge) {
	if !e.spellReach(c, o, s) {
		return
	}
	switch s.Kind {
	case "raid_spell":
		e.raidImpact(c, o, s)
	case "recall":
		e.recall(c)
	case "pet_revive":
		if e.academy != nil && c.Companion != nil && distance(c.Actor.Position, c.Companion.Position) <= 600 && e.geo.Sight(c.Actor.Position, c.Companion.Position, 0) && e.academy.revivePet(c.Companion, e.at, 100) {
			e.log("pet_revived", c, c, 6387)
		}
	case "cubic":
		e.addCubic(c, s)
	case "corpse":
		if c.BaseClass == 13 && c.Companion == nil {
			e.landCompanion(c, s, q)
			if c.Companion != nil {
				c.Companion.Position = o.Actor.Position
				o.Consumed = true
				e.log("consume_corpse", c, o, int64(s.ID))
			}
		}
	case "servitor", "pet_heal":
		e.landCompanion(c, s, q)
	case "focus":
		c.Combo.gain(e.at, min(7, s.Level))
		e.log("focus", c, c, int64(c.Combo.Count))
	case "convert", "recharge":
		if !c.party(o) || s.Power <= 0 || o.MaxMP <= o.MP {
			return
		}
		amount := min(s.Power, o.MaxMP-o.MP)
		o.MP += amount
		e.log(s.Kind, c, o, amount)
	case "self":
		if c == o {
			e.status(c, c, s)
		}
	case "dispel":
		e.dispel(c, o, s, q)
	case "buff":
		for _, a := range e.skillRange(c, s) {
			if c.party(a) && (s.Aura || a == o) && e.reaches(c, a, s) && e.useful(a, s) {
				e.status(c, a, s)
			}
		}
	case "taunt":
		for _, a := range e.skillRange(c, s) {
			if a.id < 0 && (s.Aura || o == a) && c.enemy(a) && e.reaches(c, a, s) {
				if e.regions != nil && e.world.Guards[-a.id].Raid != nil {
					e.world.Guards[bossSlot(e.world.Guards[-a.id].Raid.Boss)].Raid.Engaged = true
				}
				a.Aggressor = c.id
				a.HitAt = e.at
				e.log("taunt", c, a, int64(s.ID))
			}
		}
	case "control", "debuff":
		for _, a := range e.skillRange(c, s) {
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
			if !e.lands(c, a, s, q) {
				e.log("resist", c, a, int64(s.ID))
				continue
			}
			e.status(c, a, s)
		}
	case "damage":
		targets := e.victims(c, o, s)
		if len(targets) == 0 || !s.compatible(c.Weapon.Kind) {
			return
		}
		count := 0
		if need := s.required(); need > 0 {
			count = c.Combo.consume(need)
			if count == 0 {
				return
			}
			e.log("combo", c, o, int64(s.ID))
		}
		if s.ID == 345 || s.ID == 346 {
			c.Combo.gain(e.at, 7)
		}
		for _, a := range targets {
			if s.Physical {
				if n := e.physical(c, a, s, q); n > 0 {
					n = int64(math.Round(float64(n) * s.comboFactor(count)))
					e.skillHit(c, a, s, n)
				}
				continue
			}
			raw := e.rawDamage(c, a, s, q)
			if raw <= 0 {
				continue
			}
			if c.critRate() > e.world.roll()*1000 {
				raw *= 4
				e.log("magic_crit", c, a, int64(s.ID))
			}
			n := max(1, int64(raw))
			if s.ID == 1234 {
				heal := min(c.MaxHP-c.HP, min(a.HP, n)*40/100)
				c.HP += heal
				e.log("vampiric_claw", c, a, heal)
			}
			e.damage(blow{c, a, n}, "magic")
		}
	}
}

func (e *encounter) magic() {
	for _, c := range e.all {
		if c.Combo.Count > 0 && e.at >= c.Combo.Until {
			c.Combo = Combo{}
		}
		c.Effects = slices.DeleteFunc(c.Effects, func(s Status) bool { return s.Until <= e.at })
		if !c.present() {
			c.Casting = nil
			continue
		}
		if c.MaxMP > 0 && c.RegenPerSecond > 0 {
			n := c.RegenRemainder + c.RegenPerSecond*e.elapsed
			c.MP = min(c.mpLimit(), c.MP+n/1000)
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
		if o := e.byID[cast.Target]; o != nil && (cast.Skill.Kind != "corpse" || cast.CorpseAt == o.Actor.DeadAt) {
			if e.grid == nil && len(e.all) >= 64 && (cast.Skill.Aura || cast.Skill.Radius > 0) {
				e.indexCombat()
			}
			e.land(c, o, cast.Skill, cast.Charge)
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
