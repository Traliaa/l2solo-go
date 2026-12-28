package siegepreview

import (
	"math"
	"slices"
)

type Cubic struct {
	ID, Level                            int
	Source, Power, Next, Period, Expires int64
	Chance                               float64
}

func (c *combatant) slots() int {
	if c.Training == nil {
		return 1
	}
	return max(1, 1+c.Training.Known[143])
}
func (e *encounter) planCubic(c *combatant) {
	if len(c.Cubics) >= c.slots() {
		return
	}
	var best Skill
	for _, x := range c.Calls {
		s := x.Spell
		if s.Kind != "cubic" || s.ID <= best.ID || !c.ready(s, e.at, 0) || slices.ContainsFunc(c.Cubics, func(v Cubic) bool { return v.ID == x.Stats.NPCID }) {
			continue
		}
		best = s
	}
	if best.ID > 0 {
		e.begin(c, c, best)
	}
}
func (e *encounter) addCubic(c *combatant, s Skill) {
	for _, x := range c.Calls {
		if x.Spell.ID != s.ID || x.Spell.Level != s.Level || x.Active <= 0 || x.Life <= 0 {
			continue
		}
		for _, o := range e.all {
			if o != c && (!s.Aura || !o.present() || !c.party(o)) {
				continue
			}
			v := Cubic{ID: x.Stats.NPCID, Source: c.id, Level: s.Level, Power: s.Power, Chance: x.Chance, Period: x.Active, Next: e.at + x.Active, Expires: e.at + x.Life}
			o.Cubics = slices.DeleteFunc(o.Cubics, func(a Cubic) bool { return a.ID == v.ID })
			for len(o.Cubics) >= o.slots() {
				o.Cubics = o.Cubics[1:]
			}
			o.Cubics = append(o.Cubics, v)
			e.log("cubic", c, o, int64(v.ID))
		}
		return
	}
}
func (e *encounter) cubicActions() {
	for _, c := range e.all {
		if len(c.Cubics) == 0 || !c.present() {
			continue
		}
		c.Cubics = slices.DeleteFunc(c.Cubics, func(v Cubic) bool { return v.Expires <= e.at || v.Period <= 0 })
		for i := range c.Cubics {
			v := &c.Cubics[i]
			if v.Next > e.at {
				continue
			}
			v.Next += (1 + (e.at-v.Next)/v.Period) * v.Period
			if v.ID != 3 && e.world.roll()*100 >= v.Chance {
				continue
			}
			o := c
			if v.ID != 3 {
				o = e.byID[c.Focus]
				if o == nil || !o.present() || !c.enemy(o) || o.protected() || c.party(o) || o.id < 0 && !o.monster() {
					continue
				}
				a, b := c.Actor.Position, o.Actor.Position
				if math.Hypot(a.X-b.X, a.Y-b.Y) > 900 {
					continue
				}
			}
			used := e.used[c.id]
			e.fireCubic(c, o, *v)
			e.used[c.id] = used
		}
	}
}
func cubicValue(rank int, values ...int) int64 {
	return int64(values[min(len(values), max(1, rank))-1])
}
func (e *encounter) fireCubic(c, o *combatant, v Cubic) {
	s := Skill{Level: v.Level, Kind: "debuff", BaseChance: 80, Duration: 120000}
	switch v.ID {
	case 1, 2:
		power, percent := cubicValue(v.Level, 26, 31, 36, 41, 45, 48, 51, 54), int64(20)
		if v.ID == 2 {
			power, percent = cubicValue(v.Level, 29, 33, 39, 43, 46, 50, 53), 40
		}
		n := magicHit(float64(v.Power), power, o)
		before := o.HP
		e.damage(blow{c, o, n}, "cubic_drain")
		c.HP += min(c.MaxHP-c.HP, min(before, n)*percent/100)
		return
	case 3:
		n := min(c.MaxHP-c.HP, cubicValue(v.Level, 201, 241, 281, 314, 339, 361, 382))
		c.HP += n
		e.log("cubic_heal", c, c, n)
		return
	case 4:
		s.ID, s.Effect, s.BaseChance, s.Duration, s.Power = 4052, "poison", 70, 30000, cubicValue(v.Level, 31, 38, 44, 44, 44, 48)
	case 5:
		k := int(e.world.roll() * 3)
		s.ID, s.Factor, s.Effect = 4053+k, .77, []string{"curse_weakness", "decrease_p_def", "decrease_atk_spd"}[k]
	case 6:
		s.ID, s.Effect, s.BaseChance = 4164, "paralyze", 15
	case 7:
		s.ID, s.Effect, s.Duration, s.BaseChance, s.Power = 4165, "icy_air", 15000, 0, cubicValue(v.Level, 77, 77, 77, 94, 94, 108, 108, 118, 118)
	case 8:
		s.ID, s.Effect, s.Duration = 4166, "stun", 9000
	default:
		return
	}
	e.auxEffect(c, o, s, float64(v.Power))
}
func magicHit(atk float64, power int64, o *combatant) int64 {
	return max(1, int64(91*math.Sqrt(max(0, atk))*float64(power)/max(1, o.mDef())))
}
func (e *encounter) auxEffect(c, o *combatant, s Skill, atk float64) {
	if !o.needs(s, e.at) {
		return
	}
	caster := *c.Fighter
	caster.MAtk = atk
	src := *c
	src.Fighter = &caster
	if !e.lands(&src, o, s, Charge{}) {
		e.log("resist", c, o, int64(s.ID))
		return
	}
	e.status(c, o, s)
	if s.ID == 4052 || s.ID == 4165 || s.ID == 4259 {
		a := &o.Effects[len(o.Effects)-1]
		a.Period = 3000
		if s.ID == 4165 {
			a.Period = 1000
		}
		a.Source, a.Tick = c.id, e.at+a.Period
	}
}
func (e *encounter) periodic() {
	for _, o := range e.all {
		if !o.present() {
			continue
		}
		for i := range o.Effects {
			a := &o.Effects[i]
			c := e.byID[a.Source]
			if c == nil || a.Period <= 0 || a.Tick <= 0 {
				continue
			}
			for a.Tick <= min(e.at, a.Until) {
				a.Tick += a.Period
				if a.Skill.Kind == "potion_hot" {
					n := min(o.MaxHP-o.HP, a.Skill.Power)
					o.HP += n
					e.events = append(e.events, CombatEvent{"potion_heal", o.id, o.id, n})
					continue
				}
				if a.Skill.Kind == "raid_hot" {
					o.HP = min(o.MaxHP, o.HP+a.Skill.Power)
					continue
				}
				used := e.used[c.id]
				e.damage(blow{c, o, a.Skill.Power}, "dot")
				e.used[c.id] = used
				if !o.present() {
					break
				}
			}
			if !o.present() {
				break
			}
		}
	}
}
