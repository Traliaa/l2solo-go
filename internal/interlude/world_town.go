package interlude

import "time"

// Do not dispatch a supply runner while an ally needs help.
func (t *huntingParty) underAttack() bool {
	for _, s := range t.members {
		for _, n := range s.visible {
			if n != nil && n.monster() {
				if a := botEnemy(n); a != nil && (a == s.actor || t.threatRank(a) > 0) {
					return true
				}
			}
		}
	}
	return false
}

// The movement handler uses the session clock. Start new supply legs on
// the decision tick so accelerated worlds cannot borrow elapsed travel time.
func (trip *courseTrip) walk(m *courseMap, dest point, now time.Time) error {
	s := trip.actor
	if err := m.walk(s, dest, now); err != nil {
		return err
	}
	if trip.step.restock != nil && len(s.move.path) > 0 {
		s.move.start = now
	}
	return nil
}

type townStore struct {
	vendor *npc
	list   int32
}
type supplyRun struct {
	vendor *npc
	field  point
	cart   [2]offer
}

// Only buy charges that the equipped weapon and the hunting rotation can use.
func (s *play) huntShotKind() int {
	for _, d := range s.base().skills {
		if d.disabled || d.Attack == nil {
			continue
		}
		switch d.ID {
		case 1177, 1090, 1147:
			return 2
		}
	}
	return 1
}
func (s *play) usableCharge(id int32, k int) int32 {
	d := s.game.defs[id]
	if d.shot() != k || d.shotSkill <= 0 || !d.stackable || id >= 6535 && id <= 6540 {
		return 0
	}
	return s.shotCost(d)
}
func (s *play) ownedCharge(k int) int32 {
	for _, v := range s.bag() {
		if v.def.shot() != k {
			continue
		}
		if cost := s.usableCharge(v.ItemID, k); cost > 0 && v.Quantity >= cost {
			return v.ItemID
		}
	}
	return 0
}
func (s *play) enableHuntShots(now time.Time) error {
	if !s.worldBot || s.game.server.ID != 1 || !s.ownsCharacter() {
		return nil
	}
	k := s.huntShotKind()
	if s.shots.loaded[k] != 0 {
		return nil
	}
	if id := s.ownedCharge(k); id != 0 {
		return s.processAt(s.ctx, packet{0xd0}.short(5).ints(id, 1), now)
	}
	return nil
}

// One purchase, at most ten percent of available adena including tax.
// Reserve one potion first, then up to twenty complete weapon charges.
func (s *play) stockCart(items []offer, k int, shots bool) [2]offer {
	var cart [2]offer
	budget := s.count(57) / 10
	for _, v := range items {
		if v.price <= 0 {
			continue
		}
		if v.id == 1060 && s.canBuySupply(v) {
			v.count = 1
			cart[0] = v
			continue
		}
		if !shots || s.usableCharge(v.id, k) <= 0 {
			continue
		}
		if b := cart[1]; b.id == 0 || v.price < b.price || v.price == b.price && v.id < b.id {
			cart[1] = v
		}
	}
	if v := cart[1]; v.id != 0 {
		cost := s.shotCost(s.game.defs[v.id])
		packs := min(int32(20), (budget-cart[0].price)/v.price/cost)
		if packs <= 0 {
			cart[1] = offer{}
		} else {
			cart[1].count = packs * cost
		}
	}
	return cart
}
func (s *play) townSupplies(m *courseMap) courseStep {
	if len(m.stores) == 0 || s.count(57) < 10 {
		return courseStep{}
	}
	from := position(s.selected)
	k := s.huntShotKind()
	shots := s.shots.loaded[k] == 0 && s.ownedCharge(k) == 0
	if !shots && (s.count(1060) > 0 || !s.potion.next.IsZero()) {
		return courseStep{}
	}
	var best courseStep
	distance := 12000.0
	for _, shop := range m.stores {
		d := distance3(from, shop.vendor.location())
		if d > distance {
			continue
		}
		// Refresh the price including tax on each trip, even if a prior
		// visit was cancelled because the tax changed while travelling.
		cart := s.stockCart(s.game.buyOffers(shop.vendor, shop.list), k, shots)
		if cart == [2]offer{} {
			continue
		}
		if d == distance && best.restock != nil && (shop.vendor.id > best.restock.vendor.id || shop.vendor.id == best.restock.vendor.id && shop.list >= best.list) {
			continue
		}
		distance = d
		best = courseStep{npc: shop.vendor.data.ID, list: shop.list, restock: &supplyRun{shop.vendor, from, cart}}
	}
	return best
}
func (s *play) buyStock(n *npc, step courseStep) error {
	run := step.restock
	if n != run.vendor || s.merchant != n.id || s.selling || s.shop != step.list {
		return nil
	}
	k := s.huntShotKind()
	if current := s.stockCart(s.offers(n), k, s.shots.loaded[k] == 0 && s.ownedCharge(k) == 0); current != run.cart {
		return nil
	}
	var rows packet
	for _, v := range run.cart {
		if v.count > 0 {
			rows = rows.ints(v.id, v.count)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return s.process(s.ctx, append(packet{0x1f}.ints(step.list, int32(len(rows)/8)), rows...))
}
