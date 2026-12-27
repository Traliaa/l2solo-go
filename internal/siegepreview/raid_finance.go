package siegepreview

import (
	pop "l2solo/internal/bots/population"
	"math"
)

// The clan's warehouse is independent of castle taxes. Item 57 is adena.
// Limit caps the clan share per expedition. Zero permits stock issues only.
type RaidStore struct {
	Stock, Reserved, Demand pop.Inventory
	Resources               map[int]bool
	Limit                   int64
	CollectDues             bool
	Dues                    pop.DuesState
}

type RaidFinance struct {
	Spent, Personal, Needed int64
	PriceCap                map[int64]int64
}

func (w *RaidStore) free(id int) int64 {
	if w.Reserved[id] < 0 || w.Stock[id] <= w.Reserved[id] {
		return 0
	}
	return w.Stock[id] - w.Reserved[id]
}
func (w *RaidStore) add(id int, n int64) bool {
	if n <= 0 || w.Stock[id] < 0 || w.Stock[id] > math.MaxInt64-n {
		return false
	}
	if w.Stock == nil {
		w.Stock = pop.Inventory{}
	}
	w.Stock[id] += n
	return true
}

func (e *encounter) collectDues(s *Squad, w *RaidStore) {
	if !w.CollectDues || e.at < w.Dues.NextAt {
		return
	}
	clan := pop.BotClan{ID: s.Clan.ID, Level: s.Clan.Level}
	wallets := map[int64]pop.ClanWallet{}
	for _, m := range s.Clan.Members {
		if !m.Bot {
			continue
		}
		var member pop.ClanBot
		member.ID, member.Clan = m.ID, clan.ID
		clan.Members = append(clan.Members, member)
		if u := s.Units[m.ID]; u != nil && u.PetPlan != nil {
			q := u.PetPlan
			wallets[m.ID] = pop.ClanWallet{Adena: q.Adena, FreeBudget: q.Adena, OperatingReserve: q.Reserve}
		}
	}
	pass, ok := clan.Dues(e.at, w.Dues, wallets, pop.FundingGoal{})
	if !ok || pass.Total > 0 && !w.add(57, pass.Total) {
		return
	}
	for _, pay := range pass.Payments {
		amount := pay.Dues + pay.Investment
		s.Units[pay.Member].PetPlan.Adena -= amount
		e.events = append(e.events, CombatEvent{"raid_dues", pay.Member, clan.ID, amount})
	}
	w.Dues = pass.Next
}

type raidOrder struct {
	buyer *combatant
	stock RaidStock
	issue int
	offer *RaidOffer
	count int
	cap   int64
}

// Simulate the entire roster against one snapshot, claiming each line only
// once. Public offers are quoted again after travel, never removed in transit.
func (e *encounter) quoteRaid(p *RaidPlan, w *RaidStore) ([]raidOrder, string) {
	offers := e.world.RaidOffers
	claimed := make([]int, len(offers))
	issued := map[int]int64{}
	var orders []raidOrder
	f := &p.Finance
	f.Needed = 0
	for _, s := range p.Review.Stock {
		c := e.byID[s.Actor]
		if c == nil || c.raid != p || !c.present() {
			return nil, "raid_composition"
		}
		n := stockMissing(c, s)
		if n <= 0 {
			continue
		}
		cash := int64(0)
		if q := c.PetPlan; q != nil {
			if q.Reserve < 0 || q.Adena < 0 {
				return nil, "raid_consumables_funds"
			}
			cash = max(0, q.Adena-q.Reserve)
		}
		// Fees stay personal. When the route is unaffordable, walk instead.
		fareFor := func(pos Point) int64 {
			fee := e.fare(c, pos)
			if fee > cash || c.riding() {
				return 0
			}
			return fee
		}
		a := raidOrder{buyer: c, stock: s}
		a.issue = int(min(int64(n), w.free(s.Item)-issued[s.Item]))
		issued[s.Item] += int64(a.issue)
		n -= a.issue
		var total int64
		for n > 0 {
			best := -1
			price := math.Inf(1)
			for i, o := range offers {
				if o.Item != s.Item || o.Count <= claimed[i] || o.Price <= 0 || !validAir(o.Position) || f.PriceCap[c.id] > 0 && o.Price > f.PriceCap[c.id] {
					continue
				}
				units := min(n, o.Count-claimed[i])
				landed := float64(o.Price) + float64(fareFor(o.Position))/float64(units)
				if landed < price {
					best, price = i, landed
				}
			}
			if best < 0 {
				return nil, "raid_supplies_unavailable"
			}
			o := &offers[best]
			count := min(n, o.Count-claimed[best])
			claimed[best] += count
			n -= count
			fare := fareFor(o.Position)
			if fare < 0 || total > math.MaxInt64-fare || o.Price > (math.MaxInt64-total-fare)/int64(count) {
				return nil, "raid_consumables_funds"
			}
			total += fare + int64(count)*o.Price
			a.cap = max(a.cap, o.Price)
			if a.offer == nil {
				a.offer, a.count = o, count
			}
		}
		need := max(0, total-cash)
		if need > math.MaxInt64-f.Needed {
			return nil, "raid_consumables_funds"
		}
		f.Needed += need
		orders = append(orders, a)
	}
	if f.Spent < 0 || f.Spent > w.Limit || f.Needed > min(w.free(57), w.Limit-f.Spent) {
		return nil, "raid_consumables_funds"
	}
	return orders, ""
}

func (e *encounter) clanSupply(p *RaidPlan, w *RaidStore) bool {
	orders, reason := e.quoteRaid(p, w)
	p.Review.Reason = reason
	if reason != "" {
		return false
	}
	f := &p.Finance
	if len(orders) == 0 {
		f.Needed = 0
		return true
	}
	if f.PriceCap == nil {
		f.PriceCap = map[int64]int64{}
	}
	for _, a := range orders {
		c, id := a.buyer, a.stock.Item
		if f.PriceCap[c.id] == 0 {
			f.PriceCap[c.id] = a.cap
		}
		if e.used[c.id] || c.disabled() || c.Actor.Busy {
			continue
		}
		if c.Shots == nil {
			c.Shots = map[int]int{}
		}
		if a.issue > 0 {
			w.Stock[id] -= int64(a.issue)
			c.Shots[id] += a.issue
			e.events = append(e.events, CombatEvent{"raid_issue", c.id, int64(id), int64(a.issue)})
		}
		o := a.offer
		if o == nil {
			continue
		}
		if c.PetPlan == nil {
			c.PetPlan = &PetPlan{}
		}
		q := c.PetPlan
		cost := int64(a.count) * o.Price
		if distance(c.Actor.Position, o.Position) > 120 || !e.geo.Sight(c.Actor.Position, o.Position, 0) {
			if !e.travel(c, o.Position, 0) {
				e.move(c, o.Position, "raid_supply_walk")
			}
			continue
		}
		personal := min(cost, max(0, q.Adena-q.Reserve))
		grant := cost - personal
		if grant > w.free(57) || grant > w.Limit-f.Spent || o.Count < a.count || personal > math.MaxInt64-f.Personal {
			continue
		}
		if grant > 0 {
			w.Stock[57] -= grant
			f.Spent += grant
			f.Needed = max(0, f.Needed-grant)
			e.events = append(e.events, CombatEvent{"raid_grant", c.id, int64(id), grant})
		}
		q.Adena -= personal
		f.Personal += personal
		o.Count -= a.count
		c.Shots[id] += a.count
		e.log("raid_purchase", c, c, cost)
	}
	return false
}
