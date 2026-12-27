package siegepreview

import "math"

type Companion struct {
	Progress                    *PetProgress `json:",omitempty"`
	Actions                     []Skill
	ActionReuse                 map[int]int64
	Casting                     *SpellCast
	ShieldUntil                 int64
	Stats                       companionStats
	Position                    Point
	HP, MP, Next, Ready, Target int64
	Life, Idle, Active          int64 // remaining lifetime and losses per second, in ms
	Pain, DrainAt, Fifths       int64
	Feed, Starving              int64
	Food                        map[int]int
	Tricks                      [2]Skill
	CheckHeal, HealDue, Pending int64
	Reuse                       [2]int64
	OwnerHate, PetHate          int64
}

func (p *Companion) transfer(from Point, damage int64) int64 {
	if p == nil || p.Life <= 0 || p.HP <= 1 || damage <= 0 || p.Pain <= 0 || distance(from, p.Position) > 4000 {
		return 0
	}
	n := min(p.HP-1, damage*min(100, p.Pain)/100)
	p.HP -= n
	return n
}

func (p *Companion) eat(food map[int]int) int {
	if p.Feed*100 >= 55*p.Stats.MaxFeed {
		return 0
	}
	item, value := 2515, int64(150)
	switch p.Stats.NPCID {
	case 12311, 12312, 12313:
		item = 4038
	case 12526, 12527, 12528:
		item, value = 5169, 450
		if food[item] <= 0 {
			item, value = 5168, 200
		}
	case 12780, 12781, 12782:
		item = 7582
	}
	if food[item] <= 0 {
		return 0
	}
	food[item]--
	p.Feed = min(p.Stats.MaxFeed, p.Feed+value)
	return item
}

func (e *encounter) upkeep() {
	for _, c := range e.all {
		p := c.Companion
		if p == nil {
			continue
		}
		if c.Wyvern != nil {
			e.feedWyvern(c)
			continue
		}
		// Old snapshots stored level and vitals without experience.
		if p.Progress == nil && p.Life == 0 && e.academy != nil {
			if v, ok := e.academy.pets[[2]int{p.Stats.NPCID, p.Stats.Level}]; ok {
				p.Progress = &PetProgress{Exp: v.Exp}
				e.academy.refreshPet(p)
			}
		}
		if p.Progress != nil {
			if p.Progress.DeadUntil > 0 {
				if e.at >= p.Progress.DeadUntil {
					c.Companion = nil
					e.events = append(e.events, CombatEvent{"pet_expired", c.id, c.id, 0})
				}
				continue
			}
			if !c.Actor.Alive {
				p.Next = e.at + 10000
				continue
			}
			if e.academy != nil {
				e.academy.equipPet(p)
			}
		}
		if !c.Actor.Alive || p.HP <= 0 || c.Actor.GolemSkill != 0 || c.Actor.Summoning != 0 {
			c.Companion = nil
			continue
		}
		if p.Life > 0 {
			if e.at >= p.Next {
				ticks := 1 + (e.at-p.Next)/1000
				p.Next += ticks * 1000
				loss := p.Idle
				if p.Target != 0 {
					loss = p.Active
				}
				p.Life -= ticks * loss
				if p.Life <= 0 {
					c.Companion = nil
					e.events = append(e.events, CombatEvent{"unsummon", c.id, c.id, 0})
					continue
				}
			}
			if p.Pain > 0 && e.at >= p.DrainAt {
				ticks := 1 + (e.at-p.DrainAt)/3000
				p.DrainAt += ticks * 3000
				cost := p.Fifths + ticks*(p.Pain/10)
				if cost > c.MP*5 {
					// Settle affordable intervals even if a long step reaches exhaustion.
					c.MP = 0
					p.Pain, p.Fifths = 0, 0
					e.events = append(e.events, CombatEvent{"pain_off", c.id, c.id, 0})
				} else {
					c.MP -= cost / 5
					p.Fifths = cost % 5
				}
			}
			continue
		}
		if p.Stats.MaxFeed <= 0 || p.Next <= 0 {
			continue
		}
		for p.Next <= e.at {
			loss := p.Stats.FeedNormal
			if p.Target != 0 || c.riding() && c.LastStrike > 0 && p.Next-c.LastStrike <= 10000 {
				loss = p.Stats.FeedBattle
			}
			p.Feed = max(0, p.Feed-loss)
			food := p.Food
			if c.riding() {
				food = c.MountFood
			}
			item := p.eat(food)
			if item != 0 {
				e.events = append(e.events, CombatEvent{"feed", c.id, c.id, int64(item)})
			}
			if p.Feed == 0 && c.riding() {
				e.dismount(c)
			}
			if p.Feed > 0 {
				p.Starving = 0
			} else if p.Starving == 0 {
				p.Starving = p.Next
			} else if p.Next-p.Starving >= 60000 {
				c.Companion = nil
				e.events = append(e.events, CombatEvent{"starved", c.id, c.id, 0})
				break
			}
			p.Next += 10000
		}
	}
}

func (e *encounter) petReach(c *combatant, r float64) bool {
	p := c.Companion
	return p != nil && p.HP > 0 && distance(c.Actor.Position, p.Position) <= r && e.geo.Sight(c.Actor.Position, p.Position, 0)
}
func (e *encounter) landCompanion(c *combatant, s Skill, q Charge) {
	p := c.Companion
	if s.Kind == "pet_heal" {
		if !e.petReach(c, s.Range) {
			return
		}
		n := s.Power
		if q.Blessed {
			n = n * 15 / 10
		} else if q.Count > 0 {
			n = n * 13 / 10
		}
		n = min(n, p.Stats.MaxHP-p.HP)
		p.HP += n
		e.log("pet_heal", c, c, n)
		return
	}
	if p != nil || c.Actor.GolemSkill != 0 || c.Actor.Summoning != 0 {
		return
	}
	for _, x := range c.Calls {
		if x.Spell.ID != s.ID || x.Spell.Level != s.Level {
			continue
		}
		v := x.Stats
		if v.MaxHP <= 0 {
			v.MaxHP = max(1, int64(float64(c.MaxHP)*1.15))
		}
		if v.PAtk <= 0 {
			v.PAtk = max(1, c.Attack*.85)
		}
		if v.PDef <= 0 {
			v.PDef = max(1, c.Defence*.8)
		}
		if v.AtkSpd <= 0 {
			v.AtkSpd = max(1, c.AttackSpeed)
		}
		if v.Run <= 0 {
			v.Run = c.Speed
		}
		if v.MAtk <= 0 {
			v.MAtk = max(1, c.MAtk)
		}
		if v.MaxMP <= 0 && len(x.Actions) > 0 {
			v.MaxMP = c.MaxMP
		}
		c.Companion = &Companion{Actions: x.Actions, Stats: v, HP: v.MaxHP, MP: v.MaxMP, Position: c.Actor.Position, Next: e.at + 1000, Life: x.Life, Idle: x.Idle, Active: x.Active}
		e.log("summon", c, c, int64(v.NPCID))
		return
	}
}
func (e *encounter) maintain(c *combatant) {
	if e.used[c.id] || c.Actor.Busy || c.Actor.CastingSeal != 0 || c.ReadyAt > e.at || c.has("silence") || c.Casting != nil {
		return
	}
	p := c.Companion
	if c.BaseClass == 13 && p == nil && e.necromancy(c) {
		return
	}
	var best Skill
	for _, x := range c.Calls {
		s := x.Spell
		if s.ID <= best.ID || !c.ready(s, e.at, 0) {
			continue
		}
		if p == nil && s.Kind == "servitor" || s.Kind == "pet_heal" && p != nil && wantsHeal(p.HP, p.Stats.MaxHP) && e.petReach(c, s.Range) {
			best = s
		}
	}
	if best.ID != 0 {
		e.begin(c, c, best)
		return
	}
	if p != nil && p.Life > 0 && p.Pain == 0 && c.PainRank >= 1 && c.PainRank <= 5 {
		cost := [...]int64{0, 7, 9, 11, 12, 13}[c.PainRank]
		if c.MP >= cost {
			c.MP -= cost
			p.Pain = int64(10 * c.PainRank)
			p.DrainAt = e.at + 3000
			e.log("pain_on", c, c, p.Pain)
			return
		}
	}
	e.planCubic(c)
}

func wantsHeal(hp, total int64) bool { return hp > 0 && hp*10 < total*7 }

func (e *encounter) baby(c *combatant, p *Companion) bool {
	if p.CheckHeal == 0 {
		return false
	}
	if p.HealDue > 0 {
		if p.HealDue > e.at {
			return true
		}
		if e.petReach(c, 600) {
			n := min(c.MaxHP-c.HP, p.Pending)
			c.HP += n
			e.events = append(e.events, CombatEvent{"baby_heal", c.id, c.id, n})
		}
		p.HealDue, p.Pending = 0, 0
		return true
	}
	if e.at < p.CheckHeal {
		return false
	}
	p.CheckHeal = e.at + 1000
	i := 0
	if c.HP*5 < c.MaxHP && e.world.roll() < .75 {
		i = 1
	} else if c.HP*5 >= 4*c.MaxHP || e.world.roll() >= .25 {
		return false
	}
	s := p.Tricks[i]
	if s.ID == 0 || p.Reuse[i] > e.at || p.MP < s.Cost || !e.petReach(c, 600) {
		return false
	}
	p.MP -= s.Cost
	p.Reuse[i] = e.at + s.ReuseMS
	p.HealDue = e.at + int64(math.Ceil(float64(s.CastMS)*333/max(1, p.Stats.CastSpd)))
	p.Pending = s.Power
	p.Target = 0
	e.events = append(e.events, CombatEvent{"baby_cast", c.id, c.id, int64(s.ID)})
	return true
}
