package siegepreview

import (
	"math"
	"slices"
)

func actionBook(rows []companionRow) Book {
	b := Book{
		{4137, 1}: Skill{ID: 4137, Level: 1, Range: 500, Cost: 18, Power: 9, CastMS: 4000, ReuseMS: 8000},
		{4378, 1}: Skill{ID: 4378, Level: 1, Cost: 12, CastMS: 1800, ReuseMS: 60000, Duration: 60000},
	}
	for _, r := range rows {
		for _, l := range r.Levels {
			s := Skill{ID: r.SelfID, Level: l.Level, Power: int64(l.Power), Cost: l.MP, HP: l.HP, Range: l.Distance, CastMS: r.Time.HitTime, ReuseMS: r.Time.Reuse, Duration: r.Time.Buff}
			switch s.ID {
			case 4259:
				s.Effect, s.Kind, s.BaseChance = "toxic_smoke", "debuff", 80
				s.Power = cubicValue(l.Level, 12, 18, 24, 31, 38, 44, 48, 48, 50, 50, 51, 51)
			case 4705, 4706:
				s.Effect, s.Kind, s.Factor = "curse_of_shade", "debuff", float64(cubicValue(s.Level, 94, 92, 90))/100
			case 4138, 4260, 4707, 4233:
			default:
				continue
			}
			b[[2]int{s.ID, s.Level}] = s
		}
	}
	return b
}
func servitorActions(id int, rows []Skill, b Book) []Skill {
	out := slices.Clone(rows)
	for _, key := range map[int][]int{1276: {4378}, 1277: {4137}, 1278: {4138, 4259}}[id] {
		if s, ok := b[[2]int{key, 1}]; ok && !slices.ContainsFunc(out, func(v Skill) bool { return v.ID == key }) {
			out = append(out, s)
		}
	}
	return out
}
func (c *combatant) shadeDef() float64 {
	for _, a := range c.Effects {
		if a.Skill.Effect == "curse_of_shade" {
			return float64(cubicValue(a.Skill.Level, 95, 92, 90)) / 100
		}
	}
	return 1
}

func (e *encounter) actionTarget(c, o *combatant, p *Companion, s Skill) *combatant {
	switch s.ID {
	case 4233:
		return nil
	case 4378:
		if o != nil && p.ShieldUntil <= e.at {
			return c
		}
		return nil
	case 4707:
		if wantsHeal(c.HP, c.MaxHP) {
			return c
		}
		return nil
	case 4138:
		for _, dead := range e.all {
			if dead.corpse(e.at) && c.enemy(dead) && distance(p.Position, dead.Actor.Position) <= s.Range && o != nil && distance(dead.Actor.Position, o.Actor.Position) <= 200 && e.geo.Sight(p.Position, dead.Actor.Position, 0) {
				return dead
			}
		}
		return nil
	case 4706:
		n := 0
		for _, a := range e.all {
			if c.enemy(a) && a.present() && !a.protected() && distance(p.Position, a.Actor.Position) <= 200 && a.needs(s, e.at) {
				n++
			}
		}
		if n > 1 {
			return c
		}
		return nil
	case 4259, 4705:
		if o != nil && !o.needs(s, e.at) {
			return nil
		}
	}
	return o
}
func (e *encounter) special(c, o *combatant, p *Companion) bool {
	if cast := p.Casting; cast != nil {
		if cast.Takeover != e.world.Battle.Takeover || c.Escape.Fleeing {
			p.Casting = nil
			return false
		}
		if cast.Due > e.at {
			return true
		}
		p.Casting = nil
		used := e.used[c.id]
		e.landSpecial(c, p, cast)
		e.used[c.id] = used
		return true
	}
	if p.Ready > e.at || c.Escape.Fleeing || c.disabled() || c.Actor.Busy {
		return false
	}
	var best Skill
	var target *combatant
	for _, s := range p.Actions {
		if s.ID <= best.ID || p.ActionReuse[s.ID] > e.at || s.Cost > p.MP || s.HP >= p.HP {
			continue
		}
		a := e.actionTarget(c, o, p, s)
		if a == nil || s.Range > 0 && (distance(p.Position, a.Actor.Position) > s.Range || !e.geo.Sight(p.Position, a.Actor.Position, 0)) {
			continue
		}
		best, target = s, a
	}
	if target == nil {
		return false
	}
	if p.ActionReuse == nil {
		p.ActionReuse = map[int]int64{}
	}
	p.HP -= best.HP
	p.MP -= best.Cost
	p.ActionReuse[best.ID] = e.at + best.ReuseMS
	p.Casting = &SpellCast{Skill: best, Target: target.id, CorpseAt: target.Actor.DeadAt, Due: e.at + best.CastMS, Takeover: e.world.Battle.Takeover}
	e.events = append(e.events, CombatEvent{"servitor_cast", c.id, target.id, int64(best.ID)})
	return true
}
func (e *encounter) landSpecial(c *combatant, p *Companion, cast *SpellCast) {
	s, o := cast.Skill, e.byID[cast.Target]
	if o == nil {
		return
	}
	if s.ID == 4138 {
		if !o.corpse(e.at) || o.Actor.DeadAt != cast.CorpseAt {
			return
		}
	} else if !o.present() {
		return
	}
	center := o.Actor.Position
	if s.Range > 0 && (distance(p.Position, center) > s.Range || !e.geo.Sight(p.Position, center, 0)) {
		return
	}
	e.events = append(e.events, CombatEvent{"servitor_skill", c.id, o.id, int64(s.ID)})
	switch s.ID {
	case 4378:
		p.ShieldUntil = e.at + s.Duration
		return
	case 4707:
		c.HP = min(c.MaxHP, c.HP+s.Power)
		return
	case 4706:
		center = p.Position
	case 4138:
		o.Consumed = true
	}
	for _, a := range e.all {
		if !a.present() || !c.enemy(a) || a.protected() {
			continue
		}
		if s.ID == 4260 || s.ID == 4705 {
			if a != o {
				continue
			}
		} else if distance(center, a.Actor.Position) > 200 || !e.geo.Sight(p.Position, a.Actor.Position, 0) {
			continue
		}
		if s.Kind == "debuff" {
			e.auxEffect(c, a, s, p.Stats.MAtk)
			if s.Effect == "curse_of_shade" && a.id < 0 {
				a.Aggressor, a.HitAt = c.id, e.at
				if p.Target == a.id {
					p.PetHate += s.Power
				}
			}
			continue
		}
		before := a.HP
		n := magicHit(p.Stats.MAtk, s.Power, a)
		if s.ID == 4137 {
			n = int64(math.Floor(float64(n) * a.modifier(4137)))
		}
		e.damage(blow{c, a, n}, "pet_hit")
		if p.Target == a.id {
			p.PetHate += n
		}
		if s.ID == 4260 {
			p.HP = min(p.Stats.MaxHP, p.HP+min(before, n)/5)
		}
	}
}
