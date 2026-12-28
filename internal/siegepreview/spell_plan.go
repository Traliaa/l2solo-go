package siegepreview

import (
	"math"
	"slices"

	p "l2solo/internal/bots/population"
)

func (e *encounter) skillRange(c *combatant, s Skill) []*combatant {
	if s.Aura && (s.Kind == "taunt" || s.Kind == "control" || s.Kind == "debuff") {
		return e.areaNPCs(c.Actor.Position, s.Radius)
	}
	if (s.Kind == "buff" || s.Kind == "recharge") && c.raid == nil {
		return e.clanRoster(c)
	}
	r := s.Range
	if s.Aura {
		r = s.Radius
	}
	return e.nearby(c.Actor.Position, r)
}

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
	return distance(c.Actor.Position, o.Actor.Position) <= reach && e.visible(c, o)
}

func (e *encounter) reserved(c, o *combatant, s Skill) bool {
	var incoming float64
	for _, ally := range e.clanRoster(c) {
		cast := ally.Casting
		if cast == nil || ally.clan != c.clan || ally == c {
			continue
		}
		other := cast.Skill
		if cast.Target != o.id && (other.Kind != "buff" || !other.Aura || !ally.party(o) || !e.reaches(ally, o, other)) {
			continue
		}
		if s.Kind == "damage" && other.Kind == "damage" && cast.Due <= e.at+s.CastMS {
			incoming += .8 * e.rawDamage(ally, o, other, cast.Charge)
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

func (e *encounter) useful(c *combatant, s Skill) bool {
	var risks map[string]bool
	if element(s.ID) != "" || s.ID == 1352 {
		risks = e.incoming(c)
		if s.ID != 1352 && !risks[element(s.ID)] {
			return false
		}
	}
	if s.ID == 310 && (c.caster() || c.Weapon.Kind == "Weapon.Bow") {
		return false
	}
	return (p.BuffActor{Role: c.role(), BaseClass: c.BaseClass, Caster: c.caster(), Shield: c.Shield, Bow: c.Weapon.Kind == "Weapon.Bow"}).Useful(s.Effect, risks)
}

func (e *encounter) supportSkill(c *combatant) bool {
	for _, s := range c.Skills {
		if s.Kind != "recharge" || !c.ready(s, e.at, 0) || float64(c.MP-s.Cost)/float64(c.MaxMP) <= .35 {
			continue
		}
		var target *combatant
		for _, o := range e.skillRange(c, s) {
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
		if c.role() == "mage" && c.recent(e.at, 4000) && s.Kind == "buff" {
			continue
		}
		if s.Kind != "buff" || !c.ready(s, e.at, .35) || c.role() == "healer" && c.MP*2 < c.MaxMP {
			continue
		}
		for _, o := range e.skillRange(c, s) {
			if (s.ID == 1232 || s.ID == 1238) && o != c && o.role() != "tank" {
				continue
			}
			if !c.party(o) || !e.useful(o, s) || !o.needs(s, e.at) || !e.reaches(c, o, s) || e.reserved(c, o, s) {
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
	// Pure damage rotations never need a sorted list of control targets.
	if !slices.ContainsFunc(c.Skills, func(s Skill) bool { return s.Kind == "control" || s.Kind == "debuff" || s.Kind == "taunt" }) {
		return e.tryDispel(c, main) || e.attackSkill(c, main)
	}
	foes := e.foes[:0]
	for _, o := range e.nearby(c.Actor.Position, 950) {
		if o.present() && c.enemy(o) && !o.disabled() && distance(c.Actor.Position, o.Actor.Position) <= 950 {
			foes = append(foes, o)
		}
	}
	e.foes = foes[:0]
	foeCount := len(foes)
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
		if s.Aura && n >= 2 {
			return e.begin(c, c, s)
		}
	}
	if e.tryDispel(c, main) {
		return true
	}
	// Only divert control from the main target to an actual threat to our group.
	foes = slices.DeleteFunc(foes, func(o *combatant) bool {
		if o == main {
			return false
		}
		victim := e.byID[o.Focus]
		return (victim == nil || !c.party(victim) || o.FocusUntil < e.at) && (c.Aggressor != o.id || !c.recent(e.at, 4000))
	})
	slices.SortStableFunc(foes, func(a, b *combatant) int {
		if a == main || b == main {
			return prefer(a != main, b != main)
		}
		return int(math.Round(distance(c.Actor.Position, a.Actor.Position))) - int(math.Round(distance(c.Actor.Position, b.Actor.Position)))
	})
	for _, o := range foes {
		for _, s := range c.controlOrder(o) {
			if s.Kind != "control" && s.Kind != "debuff" {
				continue
			}
			if key := element(s.ID); key != "" {
				if o != main || !slices.ContainsFunc(c.Skills, func(n Skill) bool { return n.Kind == "damage" && element(n.ID) == key }) {
					continue
				}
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
				if foeCount < 2 && (victim == nil || victim.role() != "healer" && victim.role() != "buffer" && victim.id != e.world.Squads[c.clan].Clan.Leader) {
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
	return e.attackSkill(c, main)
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
	if s.Aura || s.ID == 9 || s.ID == 17 {
		center = c
	}
	var list []*combatant
	for _, o := range e.areaNPCs(center.Actor.Position, s.Radius) {
		if !o.present() || o.id > 0 || !c.enemy(o) || distance(center.Actor.Position, o.Actor.Position) > s.Radius || !e.visible(c, o) {
			continue
		}
		if (s.ID == 9 || s.ID == 17) && o != target {
			from, to, other := c.Actor.Position, target.Actor.Position, o.Actor.Position
			if (to.X-from.X)*(other.X-from.X)+(to.Y-from.Y)*(other.Y-from.Y) < .5*planar(from, to)*planar(from, other) {
				continue
			}
		}
		if o.protected() || e.reserved(c, o, s) {
			return nil
		}
		list = append(list, o)
	}
	return list
}
