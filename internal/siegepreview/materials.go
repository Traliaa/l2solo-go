package siegepreview

import "math"

type materialDrop struct {
	SelfID, Min, Max int
	Chance           float64
}
type dropGroup struct {
	Overall float64
	Items   []materialDrop
}

func (a *Academy) loadMaterials(read func(string, any) error) error {
	var rows []struct {
		SelfID  int
		Rewards []dropGroup
	}
	if err := read("Npcs/Rewards/rewards.json", &rows); err != nil {
		return err
	}
	a.materials = map[int][]dropGroup{}
	for _, r := range rows {
		for _, g := range r.Rewards {
			if g.Overall <= 0 {
				continue
			}
			for _, i := range g.Items {
				if i.Chance > 0 && i.Max > 0 && (i.SelfID == 1870 || i.SelfID == 1871 || i.SelfID == 1873 || i.SelfID == 1875 || i.SelfID == 220 || i.SelfID == 291 || i.SelfID == 168 || i.SelfID == 2130 || i.SelfID == 2131) {
					a.materials[r.SelfID] = append(a.materials[r.SelfID], g)
					break
				}
			}
		}
	}
	return nil
}

func (q *PetPlan) requirements() map[int]int {
	if q == nil || q.Done {
		return nil
	}
	if q.Stage == 1 && q.Goal >= 42 && q.Goal <= 44 {
		return map[int]int{tickets[q.Goal-42].weapon: 1}
	}
	if q.Goal != 420 || q.Stage != 2 {
		return nil
	}
	if q.Deluxe {
		return map[int]int{1870: 10, 1871: 10, 2131: 1, 1873: 5, 1875: 1}
	}
	return map[int]int{1870: 10, 1871: 10, 2130: 1, 1873: 3}
}
func (g dropGroup) weight() float64 {
	total := 0.
	for _, i := range g.Items {
		total += max(0, i.Chance)
	}
	return total
}
func (g dropGroup) roll(rng func() float64) (int, int) {
	if g.Overall <= 0 || rng()*100 > min(100, g.Overall) {
		return 0, 0
	}
	r := rng() * g.weight()
	for _, i := range g.Items {
		if i.Chance <= 0 {
			continue
		}
		r -= i.Chance
		if r <= 0 {
			n := i.Min
			if i.Max > n {
				n += int(rng() * float64(i.Max-n+1))
			}
			return i.SelfID, n
		}
	}
	return 0, 0
}
func (e *encounter) materialLoot(c *combatant, npc int) {
	if e.academy == nil {
		return
	}
	q := c.PetPlan
	needs := q.requirements()
	if len(needs) == 0 {
		return
	}
	for _, g := range e.academy.materials[npc] {
		id, n := g.roll(e.world.roll)
		if n <= 0 || needs[id] <= q.Items[id] {
			continue
		}
		if q.Items == nil {
			q.Items = map[int]int{}
		}
		q.Items[id] += n
		e.events = append(e.events, CombatEvent{"material_drop", c.id, int64(id), int64(n)})
	}
}
func (e *encounter) fare(c *combatant, to Point) int64 {
	if c.PetPlan != nil && c.PetPlan.Karma > 0 || distance(c.Actor.Position, to) <= 2500 {
		return 0
	}
	return network.paths[network.town(c.Actor.Position).Key][network.town(to).Key].fee
}
func (e *encounter) buyMaterial(c *combatant, item int) bool {
	q := c.PetPlan
	seller := 0
	var price int64
	best := int64(math.MaxInt64)
	nearest := math.Inf(1)
	for _, s := range network.Supplies {
		if s[1] != item || s[2] <= 0 {
			continue
		}
		pos, ok := e.petStop(c, s[0])
		if !ok {
			continue
		}
		d := distance(c.Actor.Position, pos)
		cost := int64(s[2]) + e.fare(c, pos)
		if cost < best || cost == best && d < nearest {
			best, nearest, price, seller = cost, d, int64(s[2]), s[0]
		}
	}
	if seller == 0 || q.Reserve < 0 || q.Adena < q.Reserve || q.Adena-q.Reserve < best {
		return false
	}
	if !e.visitWithReserve(c, seller, price) {
		return true
	}
	if q.Items == nil {
		q.Items = map[int]int{}
	}
	q.Items[item]++
	q.Adena -= price
	e.events = append(e.events, CombatEvent{"material_buy", c.id, int64(item), price})
	return true
}

// Rank loaded living sources by expected useful quantity and approach distance.
func (e *encounter) gather(c *combatant) bool {
	q := c.PetPlan
	needs := q.requirements()
	if len(needs) == 0 {
		return false
	}
	best, score := 0, 0.
	for _, o := range e.all {
		if !o.monster() || !o.present() || !c.enemy(o) {
			continue
		}
		guard := e.world.Guards[-o.id]
		if guard == nil {
			continue
		}
		id := int(guard.Post.Template)
		value := useful(e.academy.materials[id], needs, q.Items)
		value /= 1 + distance(c.Actor.Position, o.Actor.Position)/1000
		if value > score {
			score, best = value, id
		}
	}
	if best != 0 {
		e.questHunt(c, []int{best}, false)
		return true
	}
	if e.regions != nil && e.seek(c, e.wanted(c), false) {
		return true
	}
	for _, id := range []int{2130, 2131, 168, 220, 291, 1870, 1871, 1873, 1875} {
		if q.Items[id] < needs[id] {
			if !e.buyMaterial(c, id) {
				e.log("missing_material", c, c, int64(id))
			}
			return true
		}
	}
	return false
}

func useful(groups []dropGroup, needs, items map[int]int) float64 {
	value := 0.
	for _, g := range groups {
		total := g.weight()
		for _, i := range g.Items {
			missing := needs[i.SelfID] - items[i.SelfID]
			if missing > 0 && i.Chance > 0 && total > 0 {
				value += min(g.Overall, 100) * i.Chance / total * min(float64(missing), float64(i.Min+i.Max)/2)
			}
		}
	}
	return value
}
