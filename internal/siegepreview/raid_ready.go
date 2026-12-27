package siegepreview

import (
	"math"
	"slices"
)

// RaidReview is serializable even when regeneration makes a fight impossible.
type RaidReview struct {
	Reason                                                       string
	Seconds, DPS, Regen, TankHP, Burst, Healing, RequiredHealing float64
	Stock                                                        []RaidStock
}
type RaidStock struct {
	Actor          int64
	Item, Required int
}
type RaidOffer struct {
	Item, Count int
	Price       int64
	Position    Point
}

func (e *encounter) gearReady(c *combatant) string {
	if c.Weapon.Kind == "" {
		return "raid_equipment"
	}
	armor := map[int]bool{}
	shield := c.Shield
	heavy := false
	if c.Bag != nil {
		for _, id := range c.Bag.Equipped {
			t := e.regions.boss.items[id]
			if t.Slot == 8 && t.Kind == "Armor.Shield" {
				shield = true
			}
			if t.Slot >= 6 && t.Slot != 7 && t.Slot != 14 {
				armor[t.Slot] = true
			}
			if t.Kind == "Armor.Chain" && t.Slot == 15 {
				heavy = true
			}
		}
		chest, legs := false, false
		for _, id := range c.Bag.Equipped {
			t := e.regions.boss.items[id]
			if t.Kind == "Armor.Chain" {
				chest = chest || t.Slot == 10
				legs = legs || t.Slot == 11
			}
		}
		heavy = heavy || chest && legs
	}
	if c.Training != nil {
		shield = shield || c.Training.Armor.ShieldID > 0
		heavy = heavy || c.Training.Armor.Kind == "Armor.Chain"
	}
	if max(len(armor), len(c.member.Armor)) < 2 {
		return "raid_equipment"
	}
	if c.role() == "tank" {
		if !shield {
			return "raid_tank_shield"
		}
		if !heavy {
			return "raid_tank_body"
		}
	}
	return ""
}
func raidAmmo(c *combatant) (item, per int) {
	grade := slices.Index([]string{"none", "d", "c", "b", "a", "s"}, c.Weapon.Rank)
	if grade < 0 {
		return 0, 0
	}
	if c.caster() && c.Weapon.Spiritshot > 0 {
		if c.Shots[3947+grade] >= c.Weapon.Spiritshot {
			return 3947 + grade, c.Weapon.Spiritshot
		}
		return 2509 + grade, c.Weapon.Spiritshot
	}
	if grade == 0 {
		return 1835, c.Weapon.Soulshot
	}
	return 1462 + grade, c.Weapon.Soulshot
}
func stockMissing(c *combatant, s RaidStock) int {
	n := c.Shots[s.Item]
	if s.Item == 1835 {
		n += c.Shots[5789]
	}
	if s.Item == 2509 {
		n += c.Shots[5790]
	}
	return max(0, s.Required-n)
}

func (e *encounter) review(ids []int64, id int) RaidReview {
	b := e.regions.boss
	r := RaidReview{Regen: b.regen[id]}
	fail := func(reason string) RaidReview { r.Reason = reason; return r }
	if len(ids) < raidPartySize || len(ids) > raidMaxMembers {
		return fail("raid_composition")
	}
	seen := map[int64]bool{}
	for i, key := range ids {
		if seen[key] {
			return fail("raid_composition")
		}
		seen[key] = true
		c := e.byID[key]
		if c == nil || !c.present() {
			return fail("raid_composition")
		}
		if i >= raidPartySize {
			continue
		}
		if reason := e.gearReady(c); reason != "" {
			return fail(reason)
		}
	}
	tank := e.byID[ids[0]]
	boss := e.regions.templates[int64(id)]
	dps := func(u Fighter) float64 {
		var sum float64
		for i, key := range ids {
			c := e.byID[key]
			if i == 1 || i == 2 || i >= raidPartySize && c.Heal > 0 && (c.role() == "healer" || c.role() == "buffer") {
				continue
			}
			profile := c.profile()
			factor := 2.
			if _, per := raidAmmo(c); i >= raidPartySize && per <= 0 {
				factor = 1
			}
			hit := float64(e.geo.Damage(c.attackPower()*factor, 0, max(1, u.Defence)))
			chance := hitChance(profile.Accuracy, (&combatant{Fighter: &u}).profile().Evasion, 0, 0, false)
			chance = math.Round(chance*20) / 20
			hit *= profile.expectedCrit()
			if c.caster() && c.MAtk > 0 && u.MDef > 0 {
				for _, s := range c.Skills {
					if s.Kind == "damage" && !s.Physical && c.jewels().cost(s.Cost) <= c.MP {
						hit = max(hit, 91*math.Sqrt(c.magicAttack()*factor)*float64(s.Power)/u.MDef)
					}
				}
			}
			sum += hit * chance * c.jewels().speed() * 1000 / float64(max(1, c.Cooldown))
		}
		return sum
	}
	r.DPS = .85 * dps(boss)
	if r.DPS <= 1.5*r.Regen {
		return fail("raid_damage_below_regeneration")
	}
	incoming := func(u Fighter) float64 {
		return float64(e.geo.Damage(u.Attack, 0, tank.pDef())) * 1000 / float64(max(1, u.Cooldown))
	}
	pressure := incoming(boss)
	var adds, addSeconds float64
	type wave struct{ duration, delay float64 }
	var waves []wave
	for _, g := range b.packs[id] {
		u := e.regions.templates[int64(g.MinionID)]
		if u.MaxHP <= 0 {
			return fail("raid_template_missing")
		}
		count := float64(g.Max)
		d := float64(u.MaxHP) * count / max(1, .65*dps(u))
		addSeconds += d
		waves = append(waves, wave{d, float64(g.RespawnMS) / 1000})
		if !g.Passive {
			adds += incoming(u) * count
		}
	}
	r.TankHP = (pressure + adds) * 12
	if float64(tank.MaxHP) < r.TankHP {
		return fail("raid_tank_survival")
	}
	base := float64(boss.MaxHP) / (r.DPS - r.Regen)
	r.Seconds = base + addSeconds
	for range 4 {
		seconds := base
		for _, wave := range waves {
			repeats := 1.
			if wave.delay > 0 {
				repeats = max(1, math.Ceil(r.Seconds/wave.delay))
			}
			seconds += wave.duration * repeats
		}
		r.Seconds = seconds
	}
	if r.Seconds > 720 {
		return fail("raid_fight_too_long")
	}
	var skillPressure float64
	for _, s := range b.skills[id] {
		a := raidRules[[2]int{s.ID, s.Level}]
		if a.Kind != "damage" && a.Kind != "damageEffect" && a.Kind != "blow" {
			continue
		}
		var total float64
		for i, key := range ids {
			if i != 0 && s.Radius == 0 {
				break
			}
			o := e.byID[key]
			burst := (&combatant{Fighter: &boss})
			hit := e.rawDamage(burst, o, s, Charge{})
			r.Burst = max(r.Burst, hit*1.3)
			if hit*1.3 > float64(o.MaxHP) {
				return fail("raid_skill_burst_survival")
			}
			total += hit
		}
		skillPressure += total / max(3, float64(s.ReuseMS)/1000, 1+float64(s.CastMS)/1000)
	}
	r.RequiredHealing = 1.25 * (max(pressure, skillPressure)*r.Seconds + adds*addSeconds*max(1, math.Ceil(r.Seconds/300)))
	for i, key := range ids {
		c := e.byID[key]
		if i == 1 || i == 2 || i >= raidPartySize && c.Heal > 0 && (c.role() == "healer" || c.role() == "buffer") {
			mana := c.MP
			for _, s := range c.Skills {
				if s.Kind == "buff" && (s.Effect == "might" || s.Effect == "shield") {
					mana -= c.jewels().cost(s.Cost)
				}
			}
			if mana < 0 {
				return fail("raid_preparation_mana")
			}
			casts := math.Ceil(r.Seconds * 1000 / float64(c.Cooldown))
			if healCost := c.jewels().cost(c.HealCost); healCost > 0 {
				casts = min(casts, math.Floor((float64(mana)+r.Seconds*float64(c.RegenPerSecond))/float64(healCost)))
			}
			r.Healing += casts * float64(tank.jewels().heal(c.Heal))
			continue
		}
		item, per := raidAmmo(c)
		if i >= raidPartySize && per <= 0 {
			continue
		}
		if per <= 0 {
			return fail("raid_shot_reserve")
		}
		r.Stock = append(r.Stock, RaidStock{key, item, int(math.Ceil(1.3 * r.Seconds * 1000 * c.jewels().speed() * float64(per) / float64(c.Cooldown)))})
	}
	if r.Healing < r.RequiredHealing {
		return fail("raid_healing_mana")
	}
	return r
}

// Offers represent finite stock in the isolated world. Requote after every
// arrival and debit only the actual purchase, never a reservation.
func (e *encounter) supply(p *RaidPlan) bool {
	if p.PrepareUntil > 0 && e.at >= p.PrepareUntil {
		p.Stage = "failed"
		p.Review.Reason = "raid_supply_timeout"
		for _, id := range p.Members {
			e.used[id] = true
		}
		return false
	}
	if len(p.Members) > 0 {
		if leader := e.byID[p.Members[0]]; leader != nil && leader.epic != nil {
			if w := e.world.Squads[leader.clan].RaidStore; w != nil {
				return e.supplyStage(p, e.clanSupply(p, w))
			}
		}
	}
	complete := true
	p.Review.Reason = ""
	for _, s := range p.Review.Stock {
		c := e.byID[s.Actor]
		if c == nil || !c.present() {
			p.Stage = "failed"
			p.Review.Reason = "raid_composition"
			return false
		}
		missing := stockMissing(c, s)
		if missing == 0 {
			continue
		}
		complete = false
		q := c.PetPlan
		if q == nil || q.Reserve < 0 || q.Adena < q.Reserve {
			p.Review.Reason = "raid_consumables_funds"
			continue
		}
		var best *RaidOffer
		price := math.Inf(1)
		for i := range e.world.RaidOffers {
			o := &e.world.RaidOffers[i]
			if o.Item != s.Item || o.Count <= 0 || o.Price <= 0 || !validAir(o.Position) {
				continue
			}
			landed := float64(o.Price) + float64(e.fare(c, o.Position))/float64(min(missing, o.Count))
			if landed < price {
				price, best = landed, o
			}
		}
		if best == nil {
			p.Review.Reason = "raid_supplies_unavailable"
			continue
		}
		count := min(missing, best.Count)
		fare := e.fare(c, best.Position)
		cash := q.Adena - q.Reserve
		if cash < fare || (cash-fare)/best.Price < int64(count) {
			p.Review.Reason = "raid_consumables_funds"
			continue
		}
		if e.used[c.id] || c.disabled() || c.Actor.Busy {
			continue
		}
		cost := int64(count) * best.Price
		if distance(c.Actor.Position, best.Position) > 120 || !e.geo.Sight(c.Actor.Position, best.Position, 0) {
			if !e.travel(c, best.Position, cost) {
				e.move(c, best.Position, "raid_supply_walk")
			}
			continue
		}
		best.Count -= count
		q.Adena -= cost
		if c.Shots == nil {
			c.Shots = map[int]int{}
		}
		c.Shots[s.Item] += count
		e.log("raid_purchase", c, c, cost)
	}
	return e.supplyStage(p, complete)
}
func (e *encounter) supplyStage(p *RaidPlan, complete bool) bool {
	if complete {
		p.Stage = "gather"
		p.PrepareUntil = 0
		return true
	}
	if p.PrepareUntil == 0 {
		p.PrepareUntil = e.at + 600000
	}
	p.Stage = "supply"
	for _, id := range p.Members {
		e.used[id] = true
	}
	return false
}
