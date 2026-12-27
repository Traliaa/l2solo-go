package siegepreview

import (
	"math"
	"slices"

	p "l2solo/internal/bots/population"
)

func (e *encounter) reaches(c, o *combatant, s Skill) bool {
	if o == nil || !o.present() {
		return false
	}
	if c == o {
		return true
	}
	reach := s.Range
	if s.Aura {
		reach = s.Radius
	}
	return distance(c.Actor.Position, o.Actor.Position) <= reach && e.geo.Visible(c.Actor.Position, o.Actor.Position)
}

func (e *encounter) reserved(c, o *combatant, s Skill) bool {
	var incoming float64
	for _, ally := range e.all {
		cast := ally.Casting
		if cast == nil || ally.clan != c.clan || ally == c {
			continue
		}
		other := cast.Skill
		if cast.Target != o.id && (other.Kind != "buff" || !other.Aura || !ally.party(o) || !e.reaches(ally, o, other)) {
			continue
		}
		if s.Kind == "damage" && other.Kind == "damage" && cast.Due <= e.at+s.CastMS {
			incoming += .8 * float64(spellDamage(ally, o, other))
			if incoming >= float64(o.HP) && incoming > 0 {
				return true
			}
		}
		if other.similar(s) && s.Kind != "damage" || other.Kind == "control" && s.Kind == "control" ||
			other.Kind == "damage" && (s.Effect == "sleep" || s.Effect == "fear") ||
			(other.Effect == "sleep" || other.Effect == "fear") && s.Kind == "damage" {
			return true
		}
	}
	return false
}

func (c *combatant) useful(s Skill) bool {
	return (p.BuffActor{Role: c.role(), BaseClass: c.BaseClass, Caster: c.caster(), Shield: c.Shield}).Useful(s.Effect, nil)
}

func (e *encounter) supportSkill(c *combatant) bool {
	for _, s := range c.Skills {
		if s.Kind != "recharge" || !c.ready(s, e.at, 0) || float64(c.MP-s.Cost)/float64(c.MaxMP) <= .35 {
			continue
		}
		var target *combatant
		for _, o := range e.all {
			if o == c || !c.party(o) || !o.restsForMP() || o.MaxMP <= 0 || float64(o.MP)/float64(o.MaxMP) >= .2 ||
				!e.reaches(c, o, s) || e.reserved(c, o, s) {
				continue
			}
			if target == nil || o.role() == "healer" && target.role() != "healer" {
				target = o
			}
		}
		if target != nil {
			return e.begin(c, target, s)
		}
	}
	for _, s := range c.Skills {
		if s.Kind == "convert" && c.ready(s, e.at, 0) && c.MP*5 < c.MaxMP && c.HP-s.HP > c.MaxHP/2 {
			return e.begin(c, c, s)
		}
		if s.Kind != "buff" || !c.ready(s, e.at, .35) || c.role() == "healer" && c.MP*2 < c.MaxMP {
			continue
		}
		for _, o := range e.all {
			if !c.party(o) || !o.useful(s) || !o.needs(s, e.at) || !e.reaches(c, o, s) || e.reserved(c, o, s) {
				continue
			}
			if s.Aura {
				return e.begin(c, c, s)
			}
			return e.begin(c, o, s)
		}
	}
	return false
}

func (e *encounter) canDebuff(c, o, main *combatant, s Skill) bool {
	if o == nil || !o.present() || !c.enemy(o) || o.disabled() || !o.needs(s, e.at) || o.ControlClaims[s.Effect] > e.at ||
		!e.reaches(c, o, s) || e.reserved(c, o, s) {
		return false
	}
	if (s.Effect == "sleep" || s.Effect == "fear") && (o == main || o.id > 0 && o.Actor.CastingSeal != 0) {
		return false
	}
	if s.Effect == "silence" && o.id > 0 && !o.caster() {
		return false
	}
	if o.has("root") && s.Kind == "control" {
		return false
	}
	return true
}

func (e *encounter) hostileSkill(c *combatant) bool {
	main := e.target(c)
	if main == nil {
		return false
	}
	var foes []*combatant
	for _, o := range e.all {
		if o.present() && c.enemy(o) && !o.disabled() && distance(c.Actor.Position, o.Actor.Position) <= 950 {
			foes = append(foes, o)
		}
	}
	slices.SortStableFunc(foes, func(a, b *combatant) int {
		if a == main || b == main {
			return prefer(a != main, b != main)
		}
		return int(math.Round(distance(c.Actor.Position, a.Actor.Position))) - int(math.Round(distance(c.Actor.Position, b.Actor.Position)))
	})
	for _, s := range c.Skills {
		if s.Kind != "taunt" || c.role() != "tank" || !c.ready(s, e.at, .08) {
			continue
		}
		n := 0
		for _, o := range foes {
			if o.id < 0 && o.Focus != c.id && e.reaches(c, o, s) {
				n++
			}
		}
		if n >= 2 {
			return e.begin(c, c, s)
		}
	}
	for _, o := range foes {
		for _, s := range c.Skills {
			if s.Kind != "control" && s.Kind != "debuff" {
				continue
			}
			keep := 0.
			if o.id < 0 && c.caster() {
				if c.MP*100 < c.MaxMP*45 && !c.recent(e.at, 4000) {
					continue
				}
				keep = .35
			}
			if s.ID == 92 {
				if c.role() != "tank" {
					continue
				}
				victim := e.byID[o.Focus]
				if len(foes) < 2 && (victim == nil || victim.role() != "healer" && victim.role() != "buffer" && victim.id != e.world.Squads[c.clan].Clan.Leader) {
					continue
				}
				keep = .10
			}
			if s.Aura && o.id > 0 {
				continue
			}
			if c.ready(s, e.at, keep) && e.canDebuff(c, o, main, s) {
				return e.begin(c, o, s)
			}
		}
	}
	var best Skill
	score := 0.
	for _, s := range c.Skills {
		if s.Kind != "damage" || !c.ready(s, e.at, reserve(c.role(), main.id > 0)) || !e.reaches(c, main, s) || e.reserved(c, main, s) {
			continue
		}
		targets := e.victims(c, main, s)
		if len(targets) == 0 {
			continue
		}
		value := 0.
		for _, o := range targets {
			value += float64(min(o.HP+o.CP, spellDamage(c, o, s)))
		}
		if value > score {
			score = value
			best = s
		}
	}
	return score > 0 && e.begin(c, main, best)
}

// As in BotAssault.fightRivals, area damage is disabled for PvP. In
// guard fights preserve sleep/fear instead of waking a protected add.
func (e *encounter) victims(c, target *combatant, s Skill) []*combatant {
	if !c.enemy(target) || target.protected() || !e.reaches(c, target, s) {
		return nil
	}
	if s.Radius <= 0 {
		return []*combatant{target}
	}
	if target.id > 0 {
		return nil
	}
	center := target
	if s.Aura {
		center = c
	}
	var list []*combatant
	for _, o := range e.all {
		if !o.present() || o.id > 0 || !c.enemy(o) || distance(center.Actor.Position, o.Actor.Position) > s.Radius || !e.geo.Visible(c.Actor.Position, o.Actor.Position) {
			continue
		}
		if o.protected() || e.reserved(c, o, s) {
			return nil
		}
		list = append(list, o)
	}
	return list
}

func spellDamage(c, o *combatant, s Skill) int64 {
	if c.MAtk <= 0 || o.MDef <= 0 || s.Power <= 0 {
		return 0
	}
	// Uncharged CT0 magic damage with resolved M.Def, no random critical.
	return max(1, int64(91*math.Sqrt(c.MAtk*c.factor("empower"))*float64(s.Power)/o.MDef))
}
