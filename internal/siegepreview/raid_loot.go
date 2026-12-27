package siegepreview

import (
	"math"
	"slices"
)

type RaidBag struct {
	Route                   *QuestPath           `json:",omitempty"`
	Access                  map[int]*AccessQuest `json:",omitempty"`
	JewelDef                float64
	Equipped                []int
	Items                   map[int]int
	Target, Received, Limit int
}
type RaidDrop struct {
	NPC, Item, Count  int
	Source, Recipient int64
}
type raidGear struct {
	Rank  string
	Kind  string
	Slot  int
	Stats equipmentStats
}
type raidItem struct {
	SelfID   int
	Template struct{ Kind string }
	Etc      struct {
		Slot int
		Rank string
	}
	Stats equipmentStats
}
type epicDrop struct {
	NPCID, ItemID, Min, Max int
	Chance                  float64
}

func (b *bossData) loadLoot(read func(string, any) error, jewels []raidItem, epics []epicDrop) error {
	b.items = map[int]raidGear{}
	b.loot = map[int][]dropGroup{}
	for _, name := range []string{"Weapons/weapons", "Armors/armors"} {
		var rows []raidItem
		if err := read("Items/"+name, &rows); err != nil {
			return err
		}
		jewels = append(jewels, rows...)
	}
	for _, v := range jewels {
		b.items[v.SelfID] = raidGear{Kind: v.Template.Kind, Slot: v.Etc.Slot, Rank: v.Etc.Rank, Stats: v.Stats}
	}
	for _, name := range []string{"rewards", "c4_low_level_raid_bosses", "c4_raid_bosses", "c4_raid_boss_minions"} {
		var rows []struct {
			SelfID  int
			Rewards []dropGroup
		}
		if err := read("Npcs/Rewards/"+name, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			if name == "rewards" && len(b.sites[row.SelfID]) == 0 {
				continue
			}
			b.loot[row.SelfID] = row.Rewards
		}
	}
	for _, v := range epics {
		groups := slices.DeleteFunc(b.loot[v.NPCID], func(g dropGroup) bool {
			return slices.ContainsFunc(g.Items, func(i materialDrop) bool { return i.SelfID == v.ItemID })
		})
		b.loot[v.NPCID] = append(groups, dropGroup{v.Chance, []materialDrop{{v.ItemID, v.Min, v.Max, 100}}})
	}
	return nil
}

// ProgressionRates at the base rate. The level penalty only changes the group roll.
func (g dropGroup) raidRoll(gap int, roll func() float64) (int, int) {
	chance := g.Overall
	if gap >= 9 {
		chance = max(.0001, math.Round(chance*max(0., 1-.09*float64(gap-8))/3*10000)/10000)
	}
	if roll()*100 >= min(100, chance) {
		return 0, 0
	}
	base := func(v materialDrop) float64 { return max(0, g.Overall*v.Chance/100) }
	weight := 0.
	for _, v := range g.Items {
		weight += min(100, base(v))
	}
	r := roll() * weight
	for _, v := range g.Items {
		r -= min(100, base(v))
		if r >= 0 {
			continue
		}
		scaled := max(100, base(v))
		n := int(scaled / 100)
		if roll()*100 < math.Mod(scaled, 100) {
			n++
		}
		count := 0
		for range n {
			count += v.Min
			if v.Max > v.Min {
				count += int(roll() * float64(v.Max-v.Min+1))
			}
		}
		return v.SelfID, max(1, count)
	}
	return 0, 0
}
func (g raidGear) score(c *combatant) float64 {
	if g.Slot == 7 || g.Slot == 14 {
		if c.caster() {
			return g.Stats.MAtk
		}
		return g.Stats.PAtk
	}
	return g.Stats.PDef + g.Stats.MDef
}
func (b bossData) upgrade(c *combatant, id int) float64 {
	g, ok := b.items[id]
	if !ok {
		return math.Inf(-1)
	}
	weapon := g.Slot == 7 || g.Slot == 14
	if weapon && g.Kind != c.Weapon.Kind || g.Slot == 8 && !c.Shield && c.role() != "tank" {
		return math.Inf(-1)
	}
	if (g.Slot == 10 || g.Slot == 11 || g.Slot == 15) && c.Training != nil && c.Training.Armor.Kind != "" && c.Training.Armor.Kind != g.Kind {
		return math.Inf(-1)
	}
	current, bonus := 0., 0.
	if weapon {
		if c.caster() {
			current = c.Weapon.Stats.MAtk
		} else {
			current = c.Weapon.Stats.PAtk
		}
	}
	check := func(key int) {
		v := b.items[key]
		if v.Slot == g.Slot || weapon && (v.Slot == 7 || v.Slot == 14) {
			current = max(current, v.score(c))
		}
	}
	if bag := c.Bag; bag != nil {
		for _, key := range bag.Equipped {
			check(key)
		}
		for key, n := range bag.Items {
			if n > 0 {
				check(key)
			}
		}
		if bag.Target == id {
			bonus = 100000
		}
		bonus -= .01 * float64(bag.Received)
	}
	gain := g.score(c) - current
	if gain <= 0 {
		return math.Inf(-1)
	}
	priority := 1.
	if weapon {
		priority = 8
	} else if g.Slot >= 6 {
		priority = 4
	}
	return bonus + priority*(gain+2)
}

func (e *encounter) raidLoot(g *Guard, source int64) {
	c := e.byID[source]
	if c == nil || c.id <= 0 {
		return
	}
	b := e.regions.boss
	npc := int(g.Post.Template)
	level := c.member.Level
	for id := range g.Raid.Damage {
		if a := e.byID[id]; a != nil && a.member.Level <= g.Unit.NPCLevel+8 {
			level = max(level, a.member.Level)
		}
	}
	for _, group := range b.loot[npc] {
		id, n := group.raidRoll(level-g.Unit.NPCLevel, e.world.wildRoll)
		if id == 0 || n <= 0 {
			continue
		}
		d := RaidDrop{NPC: npc, Item: id, Count: n, Source: source}
		to := c
		if c.epic != nil && c.raid.Boss == g.Raid.Boss {
			if w := e.world.Squads[c.clan].RaidStore; w != nil {
				n -= e.depositRaid(w, c, g, d)
				if n == 0 {
					continue
				}
				d.Count = n
			}
		}
		if id == 57 {
			if c.PetPlan == nil {
				c.PetPlan = &PetPlan{}
			}
			c.PetPlan.Adena += int64(n)
		} else {
			_, gear := b.items[id]
			fits := func(a *combatant) bool {
				bag := a.Bag
				if bag == nil || bag.Limit <= 0 {
					return true
				}
				if !gear && bag.Items[id] > 0 {
					return true
				}
				slots := 0
				for key, count := range bag.Items {
					if _, nonstack := b.items[key]; nonstack {
						slots += count
					} else if count > 0 {
						slots++
					}
				}
				if gear {
					return slots+n <= bag.Limit
				}
				return slots < bag.Limit
			}
			if gear && c.raid != nil {
				best := math.Inf(-1)
				for _, key := range c.raid.Members {
					a := e.byID[key]
					if a == nil || !a.present() || distance(a.Actor.Position, g.Unit.Actor.Position) > 1600 || !fits(a) {
						continue
					}
					score := b.upgrade(a, id)
					if score > best || score == best && !math.IsInf(score, -1) && a.id < to.id {
						to, best = a, score
					}
				}
			}
			if !fits(to) {
				e.world.Unclaimed = append(e.world.Unclaimed, d)
				continue
			}
			if to.Bag == nil {
				to.Bag = &RaidBag{}
			}
			if to.Bag.Items == nil {
				to.Bag.Items = map[int]int{}
			}
			to.Bag.Items[id] += n
			if to != c {
				to.Bag.Received++
			}
		}
		d.Recipient = to.id
		if c.raid != nil {
			c.raid.Drops = append(c.raid.Drops, d)
		}
		e.events = append(e.events, CombatEvent{"raid_loot", to.id, int64(id), int64(n)})
	}
}
