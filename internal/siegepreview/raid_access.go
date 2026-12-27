package siegepreview

import (
	"math"
	"slices"
)

// AccessQuest belongs to one fighter. Intermediate rewards are isolated from
// trade, while supplies and the final pass use the regular raid inventory.
type AccessQuest struct {
	Target  int64 `json:",omitempty"`
	Step    int
	Items   map[int]int
	Started int64
	Reason  string
}

func (e *encounter) prepareAccess(clan int64, p *RaidPlan, active map[int64]site) {
	if len(p.Members) != 0 || p.Stage == "won" || p.Stage == "failed" || p.Admitted {
		return
	}
	targets := []int{p.Boss}
	if s := p.Calendar; s != nil {
		if e.at < s.ResumeAt || p.Boss != 0 && e.at < s.MobilizeAt {
			return
		}
		if p.Boss == 0 {
			targets = s.Targets
		}
	} else if p.Boss == 0 {
		targets = []int{12211, 12372, 12899}
	}
	for _, id := range targets {
		h, ok := highEpics[id]
		if !ok || h.pass == 0 || len(e.regions.boss.sites[id]) == 0 {
			continue
		}
		if s := p.Calendar; s != nil {
			if f := s.Failures[id]; f.Count > 0 && f.Reason != "raid_failure_retry" {
				continue
			}
		}
		core := e.selectRoster(clan, id, false)
		if len(core) != raidPartySize {
			continue
		}
		ids, review := e.reinforceFor(clan, id, core, e.review(core, id), false)
		if review.Reason != "" {
			continue
		}
		missing := false
		for _, key := range ids {
			c := e.byID[key]
			if hasPass(c, id) || c.member.Level < h.level {
				continue
			}
			missing = true
			if c.Bag == nil {
				c.Bag = &RaidBag{}
			}
			b := c.Bag
			if b.Access == nil {
				b.Access = map[int]*AccessQuest{}
			}
			q := b.Access[id]
			if q == nil || q.Step < 0 || q.Step >= len(accessRoutes[id]) {
				q = &AccessQuest{Items: map[int]int{}, Started: e.at}
				b.Access[id] = q
			}
			if q.Items == nil {
				q.Items = map[int]int{}
			}
			c.raid = p
			c.access = q
			for _, mob := range accessRoutes[id][q.Step].prey {
				if x, found := e.regions.boss.access[mob]; found {
					active[x.slot] = x
				}
			}
		}
		if missing {
			// Members with a pass must not compete for the remaining personal kills.
			for _, key := range ids {
				e.byID[key].raid = p
			}
			p.Stage = "quest"
			p.Review.Reason = "raid_access_item"
			p.AccessBoss = id
			return
		}
	}
}

func (e *encounter) accessOrder(c *combatant) {
	q := c.access
	e.used[c.id] = true
	if q.Started == e.at || c.disabled() || c.Casting != nil || c.Actor.Busy || !c.present() {
		return
	}
	q.Reason = ""
	id := c.raid.AccessBoss
	step := accessRoutes[id][q.Step]
	if step.npc != 0 {
		pos, ok := e.petStop(c, step.npc)
		if !ok {
			pos, ok = e.regionalFloor(accessStops[step.npc])
		}
		if !ok {
			q.Reason = "quest_npc_unavailable"
			return
		}
		if !e.accessVisit(c, pos, 0) {
			return
		}
		if !e.finishAccessStep(c, step) {
			return
		}
		e.log("access_talk", c, c, int64(step.npc))
		return
	}
	if len(step.prey) == 0 {
		if c.Bag.Items[step.item] >= step.count {
			q.Step++
			return
		}
		e.accessPurchase(c, step)
		return
	}
	// A short respawn is cheaper than crossing an entire hunting region
	// for the next unit of ore.
	if q.Target < 0 && step.count > 1 {
		g := e.world.Guards[-q.Target]
		if g != nil && !g.Unit.Actor.Alive && g.ReturnAt > e.at && g.ReturnAt <= e.at+5000 && distance(c.Actor.Position, g.Post.Spawn) < 1200 {
			q.Reason = "quest_respawn"
			return
		}
	}
	var target *combatant
	best := math.Inf(1)
	for _, a := range e.all {
		if a.id >= 0 || !a.present() {
			continue
		}
		g := e.world.Guards[-a.id]
		if g.Raid != nil || !g.Wild || !slices.Contains(step.prey, int(g.Post.Template)) {
			continue
		}
		d := distance(c.Actor.Position, a.Actor.Position)
		if q.Target == a.id {
			target, best = a, d
			break
		}
		if d < best {
			target, best = a, d
		}
	}
	if target == nil {
		q.Reason = "quest_respawn"
		return
	}
	q.Target = target.id
	if best > 900 || !e.visible(c, target) || math.Abs(c.Actor.Position.Z-target.Actor.Position.Z) > 64 {
		pos := target.Actor.Position
		// Keep a stable approach while the creature wanders at the far end.
		if route := c.Bag.Route; route != nil && best > 1200 && distance(route.Goal, pos) < 600 && math.Abs(route.Goal.Z-pos.Z) < 64 {
			pos = route.Goal
		}
		e.accessVisit(c, pos, 0)
		return
	}
	c.questTarget = target
	delete(e.used, c.id)
}

func (e *encounter) accessVisit(c *combatant, pos Point, keep int64) bool {
	if e.questNear(c, pos, 120) {
		return true
	}
	if !e.questTravel(c, pos, keep, 120, "access_travel") {
		c.access.Reason = "quest_path"
	}
	return false
}

func (e *encounter) accessPurchase(c *combatant, s accessStep) {
	q := c.PetPlan
	if q == nil || q.Reserve < 0 || q.Adena < q.Reserve {
		c.access.Reason = "quest_funds"
		return
	}
	best := math.Inf(1)
	var offer *RaidOffer
	count := 0
	c.access.Reason = "quest_no_offer"
	stock := e.world.RaidOffers
	if stock == nil {
		for _, row := range network.Supplies {
			if row[1] != s.item {
				continue
			}
			if pos, ok := e.petStop(c, row[0]); ok {
				stock = append(stock, RaidOffer{Item: s.item, Count: s.count, Price: int64(row[2]), Position: pos})
			}
		}
	}
	for i := range stock {
		o := &stock[i]
		if o.Item != s.item || o.Count <= 0 || o.Price <= 0 || !validAir(o.Position) {
			continue
		}
		n := min(o.Count, s.count-c.Bag.Items[s.item])
		fare := e.fare(c, o.Position)
		if n <= 0 || (q.Adena-q.Reserve-fare)/o.Price < int64(n) {
			c.access.Reason = "quest_funds"
			continue
		}
		if cost := float64(o.Price) + float64(fare)/float64(n); cost < best {
			offer, count, best = o, n, cost
		}
	}
	if offer == nil {
		return
	}
	c.access.Reason = ""
	cost := offer.Price * int64(count)
	if !e.accessVisit(c, offer.Position, cost) {
		return
	}
	if c.Bag.Items == nil {
		c.Bag.Items = map[int]int{}
	}
	offer.Count -= count
	q.Adena -= cost
	c.Bag.Items[s.item] += count
	e.log("access_purchase", c, c, cost)
}

func (e *encounter) finishAccessStep(c *combatant, s accessStep) bool {
	q := c.access
	id := c.raid.AccessBoss
	need := map[int]int{}
	for _, item := range s.take {
		need[item]++
	}
	if id == 12899 && s.npc == 8271 && len(s.give) > 0 {
		need[7265] = 50
	}
	inventory := func(item int) map[int]int {
		if item == 1831 || item == 1061 {
			return c.Bag.Items
		}
		return q.Items
	}
	for item, n := range need {
		if inventory(item)[item] < n {
			q.Reason = "quest_missing_item"
			return false
		}
	}
	for item, n := range need {
		inventory(item)[item] -= n
	}
	for _, item := range s.give {
		q.Items[item]++
	}
	q.Target = 0
	q.Step++
	if q.Step == len(accessRoutes[id]) {
		pass := highEpics[id].pass
		if c.Bag.Items == nil {
			c.Bag.Items = map[int]int{}
		}
		c.Bag.Items[pass]++
		delete(c.Bag.Access, id)
		c.access = nil
		e.log("access_complete", c, c, int64(pass))
	}
	return true
}

func (e *encounter) accessHit(c, o *combatant) {
	if c.access == nil || o.id >= 0 || c.raid == nil || !c.present() {
		return
	}
	g := e.world.Guards[-o.id]
	if g == nil || !g.Wild || g.Raid != nil {
		return
	}
	q := c.access
	s := accessRoutes[c.raid.AccessBoss][q.Step]
	mob := int(g.Post.Template)
	if !slices.Contains(s.prey, mob) {
		return
	}
	switch {
	case mob >= 5165 && mob <= 5167:
		if o.HP*5 >= o.MaxHP*2 {
			return
		}
	case s.item == 4295:
		if e.world.wildRoll() >= .002 && (o.HP > 0 || e.world.wildRoll() >= .1) {
			return
		}
	default:
		if o.HP > 0 || s.chance < 1000 && e.world.wildRoll()*1000 >= float64(s.chance) {
			return
		}
	}
	if s.item != 0 {
		q.Items[s.item]++
		e.events = append(e.events, CombatEvent{"access_drop", c.id, o.id, int64(s.item)})
		if q.Items[s.item] < s.count {
			return
		}
	}
	e.finishAccessStep(c, s)
}
