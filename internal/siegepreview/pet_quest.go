package siegepreview

import (
	"math"
	"slices"
)

// PetPlan is opt-in. Goal 0 only maintains supplies. Progress and money belong to the scenario.
type PetPlan struct {
	RetrySpawn                       map[int64]int64 `json:",omitempty"`
	Karma                            int
	Goal, Race, Stage, Count, Dragon int
	Deluxe, Upgrade, Done            bool
	Adena, Reserve                   int64
	FoodTarget                       int
	Items                            map[int]int
	Quiz                             []int
}
type petRoutes struct {
	materials map[int][]dropGroup
	stops     map[int]Point
	quiz      []int
}

func (a *Academy) loadPetRoutes(read func(string, any) error) error {
	var zones []struct {
		Spawns []struct {
			SelfID int
			Coords []struct{ LocX, LocY, LocZ float64 }
		}
	}
	var quiz struct {
		Questions []struct {
			ID      int
			Answers []struct{ Correct bool }
		}
	}
	if err := read("Npcs/Spawns/spawns.json", &zones); err != nil {
		return err
	}
	if err := read("Pets/c4-wolf-quiz.json", &quiz); err != nil {
		return err
	}
	a.stops = map[int]Point{}
	for _, z := range zones {
		for _, s := range z.Spawns {
			if s.SelfID < 7000 || len(s.Coords) == 0 {
				continue
			}
			v := s.Coords[0]
			a.stops[s.SelfID] = Point{X: v.LocX, Y: v.LocY, Z: v.LocZ}
		}
	}
	// Late town gatekeepers coincide with TownRespawn in C4LateTownGatekeepers.
	// For Innadril use the town point as a preview stand-in only when the spawn is absent.
	for _, v := range network.Towns {
		if _, found := a.stops[v.Gate]; !found && (v.Gate == 8275 || v.Gate == 8320 || v.Gate == 7899) {
			a.stops[v.Gate] = v.Point
		}
	}
	for _, q := range quiz.Questions {
		for i, r := range q.Answers {
			if r.Correct {
				a.quiz = append(a.quiz, q.ID*100+i)
				break
			}
		}
	}
	return nil
}
func (e *encounter) petStop(c *combatant, id int) (Point, bool) {
	pos, ok := e.world.PetStops[id]
	if e.world.PetStops == nil {
		pos, ok = e.academy.stops[id]
		if e.regions != nil {
			if v, found := e.regions.Nearest(id, c.Actor.Position); found {
				pos, ok = v, true
			}
		}
	}
	return pos, ok && e.allowed(pos)
}
func (e *encounter) visitPetNPC(c *combatant, id int) bool { return e.visitWithReserve(c, id, 0) }
func (e *encounter) visitWithReserve(c *combatant, id int, keep int64) bool {
	pos, ok := e.petStop(c, id)
	if !ok {
		return false
	}
	if distance(c.Actor.Position, pos) > 120 || !e.geo.Sight(c.Actor.Position, pos, 0) {
		if !e.travel(c, pos, keep) {
			e.move(c, pos, "pet_travel")
		}
		return false
	}
	e.log("pet_talk", c, c, int64(id))
	return true
}

var wolfPrey = [][]int{{103, 106, 108}, {460, 308, 466}, {25, 105, 34}, {474, 476, 478}, {403, 508}}
var dragonPrey = []int{580, 233, 551, 270, 202}
var tickets = []struct {
	level, start, partner, weapon, npc int
	prey                               []int
}{
	{25, 7828, 7735, 291, 12780, []int{68, 266}},
	{26, 7829, 7097, 220, 12782, []int{171, 197}},
	{24, 7827, 7505, 168, 12781, []int{919, 920, 921}},
}

func (q *PetPlan) prey() []int {
	switch q.Goal {
	case 419:
		if q.Stage == 1 && q.Count < 50 && q.Race >= 0 && q.Race < len(wolfPrey) {
			return wolfPrey[q.Race]
		}
	case 420:
		if q.Stage == 2 && q.Count < q.hideCount() {
			return []int{231}
		}
		if q.Stage == 7 && q.Count < 20 && q.Dragon >= 0 && q.Dragon < len(dragonPrey) {
			return []int{dragonPrey[q.Dragon]}
		}
	case 42, 43, 44:
		if q.Stage == 2 && q.Count < 30 {
			return tickets[q.Goal-42].prey
		}
	}
	return nil
}
func (q *PetPlan) hideCount() int {
	if q.Deluxe {
		return 20
	}
	return 10
}
func (e *encounter) questKill(c, o *combatant) {
	q := c.PetPlan
	if q == nil || q.Done || !o.monster() {
		return
	}
	g := e.world.Guards[-o.id]
	if g == nil {
		return
	}
	id := int(g.Post.Template)
	e.materialLoot(c, id)
	if q.Goal == 420 && q.Deluxe && q.Stage >= 3 && q.Stage <= 5 && id >= 589 && id <= 599 {
		q.Stage, q.Count = 1, 0
		return
	}
	if !slices.Contains(q.prey(), id) {
		return
	}
	if q.Goal == 420 {
		chance := .3
		if q.Stage == 7 {
			chance = .5
		}
		if e.world.roll() >= chance {
			return
		}
	}
	q.Count++
	e.events = append(e.events, CombatEvent{"quest_drop", c.id, o.id, int64(q.Count)})
}
func (e *encounter) questHunt(c *combatant, ids []int, tree bool) {
	var best *combatant
	d := math.Inf(1)
	for _, o := range e.all {
		if !o.monster() || !o.present() || !c.enemy(o) {
			continue
		}
		g := e.world.Guards[-o.id]
		if g == nil || !slices.Contains(ids, int(g.Post.Template)) {
			continue
		}
		if dist := distance(c.Actor.Position, o.Actor.Position); dist < d {
			best, d = o, dist
		}
	}
	e.used[c.id] = true
	if best == nil {
		e.seek(c, ids, tree)
		return
	}
	if d > max(40, c.Reach) || tree && d > 60 || !e.geo.Sight(c.Actor.Position, best.Actor.Position, 0) {
		if e.travel(c, best.Actor.Position, 0) {
			return
		}
		e.move(c, best.Actor.Position, "pet_hunt")
		if tree {
			e.followQuest(c, c.Actor.Position)
		}
		return
	}
	if !tree {
		c.questTarget = best
		e.used[c.id] = false
		return
	}
	p := c.Companion
	if distance(p.Position, best.Actor.Position) > 40 {
		e.followQuest(c, best.Actor.Position)
		return
	}
	if p.Ready > e.at || !e.geo.Sight(p.Position, best.Actor.Position, 0) {
		return
	}
	damage := max(1, e.geo.Damage(p.Stats.PAtk, 0, best.pDef()))
	if damage >= best.HP {
		return
	}
	p.Ready = e.at + max(1, int64(500000/max(1, p.Stats.AtkSpd)))
	e.damage(blow{c, best, damage}, "pet_hit")
}
func (e *encounter) followQuest(c *combatant, to Point) {
	p := c.Companion
	speed := p.Stats.Run
	if p.Feed*2 < p.Stats.MaxFeed {
		speed *= .5
	}
	q, ok := advance(e.geo, p.Position, to, speed*float64(e.elapsed)/1000)
	m := e.world.Layout
	if ok && e.allowed(q) && (c.side != "attacker" || !m.Inside(q) || m.Inside(p.Position) || e.world.breached()) {
		p.Position = q
	}
}
func (e *encounter) petJobs(c *combatant) bool {
	q := c.PetPlan
	if q == nil || e.academy == nil || c.Wyvern != nil || c.Escape.Fleeing || c.Actor.Busy || c.Actor.CastingSeal != 0 || c.disabled() || c.Casting != nil || c.Raising != 0 {
		return false
	}
	p := c.Companion
	if p != nil && (p.Progress == nil || p.HP == 0) {
		return false
	}
	if e.used[c.id] || c.ReadyAt > e.at {
		return false
	}
	if p != nil {
		if e.shopPet(c) {
			p.Target = 0
			e.followQuest(c, c.Actor.Position)
			return true
		}
		if c.riding() || q.Goal != 421 || q.Done || c.member.Level < 45 || p.Stats.Level < 55 || petCategory(p.Stats.NPCID) != "hatchling" {
			return false
		}
		r := p.Progress
		p.Target = 0
		if r.Quest == 2 {
			var trees []int
			for i := range 4 {
				if r.Trees&(1<<i) == 0 {
					trees = append(trees, 5185+i)
				}
			}
			e.questHunt(c, trees, true)
			return true
		}
		npc := 7747
		if r.Quest == 0 {
			npc = 7610
		}
		if e.visitPetNPC(c, npc) && e.academy.PetQuest(c.Fighter, c.member.Level, npc, 0, 0) && petCategory(p.Stats.NPCID) == "strider" {
			q.Done = true
			e.log("evolve", c, c, int64(p.Stats.NPCID))
		}
		e.followQuest(c, c.Actor.Position)
		return true
	}
	if q.Done || q.Goal == 0 {
		return false
	}
	if ids := q.prey(); len(ids) > 0 {
		e.questHunt(c, ids, false)
		return true
	}
	if e.gather(c) {
		return true
	}
	return e.questTalk(c, q)
}
func (e *encounter) finishPet(c *combatant, q *PetPlan, id, level int) {
	p, err := e.academy.Pet(id, level, c.Actor.Position, e.at)
	if err != nil {
		return
	}
	c.Companion = p
	q.Done = true
	e.log("pet_reward", c, c, int64(id))
}
func (e *encounter) questTalk(c *combatant, q *PetPlan) bool {
	talk := func(n int) bool { return e.visitPetNPC(c, n) }
	switch q.Goal {
	case 42, 43, 44:
		t := tickets[q.Goal-42]
		if c.member.Level < t.level || q.Stage < 0 || q.Stage > 5 {
			return false
		}
		npc := t.start
		if q.Stage == 3 {
			npc = t.partner
		}
		if !talk(npc) {
			return true
		}
		if q.Stage == 1 {
			if q.Items[t.weapon] < 1 {
				return false
			}
			q.Items[t.weapon]--
		}
		if q.Stage == 5 {
			e.finishPet(c, q, t.npc, t.level)
			return true
		}
		q.Stage++
	case 419:
		if c.member.Level < 15 || q.Race < 0 || q.Race >= 5 || q.Stage < 0 || q.Stage > 5 {
			return false
		}
		if !talk([]int{7731, 7731, 7256, 7091, 7072, 7731}[q.Stage]) {
			return true
		}
		if q.Stage < 5 {
			q.Stage++
			q.Count = 0
			return true
		}
		if len(q.Quiz) == 0 {
			pool := slices.Clone(e.academy.quiz)
			if len(pool) < 10 {
				return true
			}
			for i := len(pool) - 1; i > 0; i-- {
				j := int(e.world.roll() * float64(i+1))
				pool[i], pool[j] = pool[j], pool[i]
			}
			q.Quiz = pool[:10]
		}
		if q.Count < 0 || q.Count >= len(q.Quiz) || !slices.Contains(e.academy.quiz, q.Quiz[q.Count]) {
			q.Stage, q.Count, q.Quiz = 2, 0, nil
			return true
		}
		e.log("wolf_answer", c, c, int64(q.Quiz[q.Count]))
		q.Count++
		if q.Count == 10 {
			e.finishPet(c, q, 12077, 15)
		}
	case 420:
		if c.member.Level < 35 || q.Stage < 0 || q.Stage > 8 {
			return false
		}
		if q.Stage == 6 {
			nearest := math.Inf(1)
			for i := range dragonPrey {
				if pos, ok := e.petStop(c, 7748+i); ok && distance(pos, c.Actor.Position) < nearest {
					q.Dragon = i
					nearest = distance(pos, c.Actor.Position)
				}
			}
		}
		if !talk([]int{7829, 7610, 7608, 7610, 7711, 7747, 7748 + q.Dragon, 7748 + q.Dragon, 7747}[q.Stage]) {
			return true
		}
		if q.Stage == 2 {
			needs := q.requirements()
			for id, count := range needs {
				if q.Items[id] < count {
					return false
				}
			}
			for id, count := range needs {
				q.Items[id] -= count
			}
		}
		if q.Stage == 8 {
			e.finishPet(c, q, 12311+int(e.world.roll()*3), 35)
			if p := c.Companion; p != nil && q.Deluxe {
				if e.world.roll() < .5 {
					p.Progress.Inventory = append(p.Progress.Inventory, 3912)
				} else {
					p.Food = map[int]int{4038: 100}
				}
			}
			return true
		}
		q.Stage++
		q.Count = 0
	default:
		return false
	}
	return true
}
