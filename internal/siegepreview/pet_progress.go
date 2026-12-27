package siegepreview

import "math"

type petGear struct {
	Category, Slot string
	Stats          struct{ PAtk, MAtk, PDef, MDef, PAtkSpd, RCrit float64 }
}

type PetProgress struct {
	Exp, SP, Lost, DeadUntil int64
	Inventory                []int
	Weapon, Armor            int
	Quest, Leaves, Trees     int
	Mounted                  bool
}

func petCategory(id int) string {
	switch id {
	case 12077:
		return "wolf"
	case 12311, 12312, 12313:
		return "hatchling"
	case 12526, 12527, 12528:
		return "strider"
	}
	return ""
}
func shareOfOwner(id int) float64 {
	switch id {
	case 12780, 12781, 12782:
		return .1
	case 12564:
		return 1
	}
	return 0
}
func levelPenalty(pet, mob int) float64 {
	d := pet - mob
	if d > 8 {
		return 0
	}
	if d > 5 {
		return 1 - float64(d)/10
	}
	return 1
}
func deathLoss(level int, delta int64) int64 {
	return int64(math.Round(float64(delta) * (6.5 - .07*float64(level)) / 100))
}
func (a *Academy) refreshPet(p *Companion) {
	r := p.Progress
	id := p.Stats.NPCID
	level := 1
	for level < 80 {
		v, ok := a.pets[[2]int{id, level + 1}]
		if !ok || r.Exp < v.Exp {
			break
		}
		level++
	}
	v := a.pets[[2]int{id, level}]
	for _, item := range []int{r.Weapon, r.Armor} {
		g, ok := a.gear[item]
		if !ok || g.Category != petCategory(id) || shareOfOwner(id) != 0 {
			continue
		}
		v.PAtk += g.Stats.PAtk
		v.MAtk += g.Stats.MAtk
		v.PDef += g.Stats.PDef
		v.MDef += g.Stats.MDef
		if g.Slot == "weapon" {
			if g.Stats.PAtkSpd > 0 {
				v.AtkSpd = g.Stats.PAtkSpd
			}
			if g.Stats.RCrit > 0 {
				v.Critical = g.Stats.RCrit
			}
		}
	}
	p.Stats = v
	p.HP, p.MP, p.Feed = min(p.HP, v.MaxHP), min(p.MP, v.MaxMP), min(p.Feed, v.MaxFeed)
	if p.CheckHeal > 0 {
		rank := max(1, level/10+max(0, (level-65)/10))
		for i := range p.Tricks {
			p.Tricks[i] = a.tricks[[2]int{4717 + i, rank}]
		}
	}
}

// Auto-equip only owned items, retaining the first item on equal scores.
func (a *Academy) equipPet(p *Companion) {
	r := p.Progress
	if r.Mounted || p.HP == 0 || shareOfOwner(p.Stats.NPCID) != 0 {
		return
	}
	var attack, defence float64
	weapon, armor := 0, 0
	for _, item := range r.Inventory {
		g, ok := a.gear[item]
		if !ok || g.Category != petCategory(p.Stats.NPCID) {
			continue
		}
		if score := g.Stats.PAtk + g.Stats.MAtk; g.Slot == "weapon" && score > attack {
			attack, weapon = score, item
		}
		if score := g.Stats.PDef + g.Stats.MDef; g.Slot == "armor" && score > defence {
			defence, armor = score, item
		}
	}
	if weapon != r.Weapon || armor != r.Armor {
		r.Weapon, r.Armor = weapon, armor
		a.refreshPet(p)
	}
}
func (a *Academy) awardPet(p *Companion, exp, sp float64) {
	if p == nil || p.Progress == nil || p.HP <= 0 || p.Progress.Mounted {
		return
	}
	r := p.Progress
	capExp := a.pets[[2]int{p.Stats.NPCID, 81}].Exp - 1
	if capExp < 0 {
		return
	}
	r.Exp = min(capExp, r.Exp+int64(math.Round(max(0, exp))))
	r.SP = min(2147483647, r.SP+int64(math.Round(max(0, sp))))
	a.refreshPet(p)
}

func (e *encounter) petDamage(c, o *combatant, n int64) {
	if e.academy == nil || !o.monster() || n <= 0 || c.Companion == nil || c.Companion.Progress == nil || shareOfOwner(c.Companion.Stats.NPCID) > 0 {
		return
	}
	if o.PetHits == nil {
		o.PetHits = map[int64]int64{}
	}
	o.PetHits[c.id] += min(o.HP, n)
	if post := e.world.Guards[-o.id]; post != nil && post.Post.Template >= 5185 && post.Post.Template <= 5188 && n < o.HP && c.Companion.Progress.Quest == 2 {
		if e.academy.PetQuest(c.Fighter, c.member.Level, int(post.Post.Template), n, e.world.roll()) {
			e.events = append(e.events, CombatEvent{"fairy_leaf", c.id, o.id, post.Post.Template})
		}
	}
}
func (e *encounter) petRewards(c, o *combatant) {
	if e.academy == nil || !o.monster() || o.MaxHP <= 0 {
		return
	}
	remaining := 1.
	for _, owner := range e.all {
		n := o.PetHits[owner.id]
		if n <= 0 {
			continue
		}
		share := min(remaining, float64(n)/float64(o.MaxHP))
		remaining -= share
		p := owner.Companion
		if p == nil || p.Progress == nil || shareOfOwner(p.Stats.NPCID) > 0 || math.Hypot(p.Position.X-o.Actor.Position.X, p.Position.Y-o.Actor.Position.Y) > 2500 {
			continue
		}
		e.rewardPet(owner, o, share*levelPenalty(p.Stats.Level, o.NPCLevel))
	}
	if c.Companion != nil {
		e.rewardPet(c, o, remaining*shareOfOwner(c.Companion.Stats.NPCID))
	}
	o.PetHits = nil
}
func (e *encounter) rewardPet(c, o *combatant, share float64) {
	p := c.Companion
	if p.Progress == nil || share <= 0 {
		return
	}
	before := p.Progress.Exp
	e.academy.awardPet(p, share*o.RewardXP, share*o.RewardSP)
	if gain := p.Progress.Exp - before; gain > 0 {
		e.events = append(e.events, CombatEvent{"pet_exp", c.id, o.id, gain})
	}
}
func (a *Academy) petDeath(p *Companion, at int64) {
	r := p.Progress
	if r.DeadUntil != 0 {
		return
	}
	v := p.Stats
	delta := a.pets[[2]int{v.NPCID, v.Level + 1}].Exp - v.Exp
	r.Lost = min(r.Exp, deathLoss(v.Level, max(0, delta)))
	r.Exp -= r.Lost
	r.DeadUntil = at + 1200000
	r.Mounted = false
	p.HP, p.Target, p.HealDue, p.Pending = 0, 0, 0, 0
	p.Casting = nil
	a.refreshPet(p)
}
func (a *Academy) revivePet(p *Companion, at int64, recovery float64) bool {
	if p == nil || p.Progress == nil || p.Progress.DeadUntil <= at || p.HP != 0 {
		return false
	}
	r := p.Progress
	r.Exp += int64(math.Round(float64(r.Lost) * min(100, max(0, recovery)) / 100))
	r.Lost, r.DeadUntil = 0, 0
	a.refreshPet(p)
	p.HP, p.MP, p.Next = p.Stats.MaxHP, p.Stats.MaxMP, at+10000
	return true
}

// PetQuest accepts verified NPC interactions and nonlethal pet hits from the scenario.
// Progress is stored on the hatchling itself, so a second pet cannot finish its quest.
func (a *Academy) PetQuest(u *Fighter, ownerLevel, npc int, damage int64, roll float64) bool {
	p := u.Companion
	if !u.Actor.Alive || ownerLevel < 45 || p == nil || p.Progress == nil || p.HP <= 0 || p.Progress.Mounted || p.Stats.Level < 55 || petCategory(p.Stats.NPCID) != "hatchling" {
		return false
	}
	r := p.Progress
	if npc >= 5185 && npc <= 5188 {
		bit := 1 << (npc - 5185)
		if r.Quest != 2 || damage <= 0 || r.Leaves <= 0 || r.Trees&bit != 0 || !(roll >= 0 && roll < .03) {
			return false
		}
		r.Leaves--
		r.Trees |= bit
		if r.Trees == 15 {
			r.Quest = 3
		}
		return true
	}
	if distance(u.Actor.Position, p.Position) > 100 {
		return false
	}
	switch {
	case npc == 7610 && r.Quest == 0:
		r.Quest = 1
	case npc == 7747 && r.Quest == 1:
		r.Quest, r.Leaves = 2, 4
	case npc == 7747 && r.Quest == 3 && r.Trees == 15:
		id := 12526 + p.Stats.NPCID - 12311
		if _, ok := a.pets[[2]int{id, p.Stats.Level}]; !ok {
			return false
		}
		r.Weapon, r.Armor, r.Quest, r.Trees, r.Leaves = 0, 0, 0, 0, 0
		p.Stats.NPCID = id
		a.refreshPet(p)
		p.HP, p.MP, p.Feed, p.Starving = p.Stats.MaxHP, p.Stats.MaxMP, p.Stats.MaxFeed, 0
		p.Target, p.OwnerHate, p.PetHate = 0, 0, 0
	default:
		return false
	}
	return true
}
