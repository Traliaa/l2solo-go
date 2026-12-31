package interlude

import "time"

type qaOutfit struct {
	townStore
	offer
}

func qaGearGrade(d itemDef) bool {
	return d.slot > 0 && d.slot < 13 && !d.stackable && !d.petRestricted && d.petSpecies == "" && !d.nonCombatRod && !d.lure && d.category != 3 && wearableGrade(d.grade, 49)
}

// First-transfer QA knights already train Shield Mastery. Use the
// matching one-hand and shield profile without changing ordinary bots.
func qaGearProfile(class int32) int32 {
	switch class {
	case 19:
		return 20
	case 32:
		return 33
	}
	return class
}

func (s *play) qaSavingForTrial() bool {
	for q := 211; q <= 233; q++ {
		if s.journal[q] > 0 {
			return true
		}
	}
	return false
}

// Use real, advertised unlimited offers. Keep half the purse and the
// existing Bartz reserve where enabled. Do not buy during a quest weapon
// check or while another improvement is waiting to be equipped.
func (s *play) qaGearBudget(now time.Time) int32 {
	if !s.qaPilot || !s.ownsCharacter() || !s.stockReady(now) || s.base().level >= 50 {
		return 0
	}
	if s.qaSavingForTrial() {
		return 0
	}
	money := s.count(57)
	budget := money / 2
	if s.bartzStock() {
		budget = min(budget, max(0, money-stockReserve(s.base().level)))
	}
	return budget
}
func (s *play) qaSupplies(m *courseMap, now time.Time) courseStep {
	stock := s.townSupplies(m)
	if stock.restock == nil {
		stock = s.qaOrcStock(m, now)
	}
	if stock.restock != nil && stock.restock.cart[1].count > 0 {
		return stock
	}
	if book := s.qaBookTrip(m, now); book.restock != nil {
		return book
	}
	if m.holyRouteAvailable() {
		if scroll := s.qaScrollTrip(m, now); scroll.restock != nil {
			return scroll
		}
	}
	if stock.restock == nil && s.qaPilot && s.selected != nil && s.selected.ClassID == 57 {
		if _, _, ore := s.qaShotPlan(); ore > 0 {
			if trip := s.qaLocalTrip(m, 1785, ore, s.supplyBudget(true)); trip.restock != nil {
				return trip
			}
		}
	}
	budget := s.qaGearBudget(now)
	if budget <= 0 || s.gearUpgrade() != 0 {
		return stock
	}
	from := position(s.selected)
	score := s.candidateScore()
	var best qaOutfit
	var gain int64
	var distance float64
	for _, v := range m.outfits {
		if v.price <= 0 || v.price > budget || s.count(v.id) != 0 {
			continue
		}
		d := s.game.defs[v.id]
		if !qaGearGrade(d) || !bartzSuitable(qaGearProfile(s.selected.ClassID), d) {
			continue
		}
		at := distance3(from, v.vendor.location())
		if at > 12000 {
			continue
		}
		delta := score(v.id)
		if delta <= 0 || delta < gain {
			continue
		}
		if delta == gain && (v.price > best.price || v.price == best.price && (at > distance || at == distance && !v.before(best))) {
			continue
		}
		v.count = 1
		if !s.fitsStock([2]offer{v.offer}) {
			continue
		}
		best, gain, distance = v, delta, at
	}
	if gain == 0 {
		return stock
	}
	return courseStep{npc: best.vendor.data.ID, list: best.list, buy: best.offer, restock: &supplyRun{vendor: best.vendor, field: from, cart: [2]offer{best.offer}, budget: budget}}
}

func (v qaOutfit) before(b qaOutfit) bool {
	if v.id != b.id {
		return v.id < b.id
	}
	if v.vendor.id != b.vendor.id {
		return v.vendor.id < b.vendor.id
	}
	return v.list < b.list
}

func (s *play) buyQAOutfit(n *npc, step courseStep) error {
	v := step.buy
	d := s.game.defs[v.id]
	if v.count != 1 || v.price <= 0 || v.price > s.qaGearBudget(s.commandTime()) || v.price > step.restock.budget || s.count(v.id) != 0 || !s.canBuySupply(v) || !qaGearGrade(d) || !bartzSuitable(qaGearProfile(s.selected.ClassID), d) || !s.fitsStock([2]offer{v}) {
		return nil
	}
	for _, live := range s.offers(n) {
		if live.id == v.id && live.price == v.price {
			return s.process(s.ctx, packet{0x1f}.ints(step.list, 1, v.id, 1))
		}
	}
	return nil
}
