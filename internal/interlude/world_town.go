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
	if trip.step.shadowField != nil {
		return trip.actor.walkCourseLeg(dest, now)
	}
	s := trip.actor
	run := trip.step.restock
	if run == nil {
		if trip.profession {
			gate, index := m.courseGate(s, dest, now, true)
			if gate == nil {
				if at, ok := trip.orcProfessionWaypoint(dest, now); ok {
					return s.walkProfessionLeg(at, now, true)
				}
			}
			return s.walkViaCourseGate(dest, gate, index, now, true)
		}
		return m.walk(s, dest, now)
	}
	leg := &run.out
	if trip.back {
		leg = &run.back
	}
	if err := leg.travel(s, dest, now); err != nil {
		return err
	}
	if len(s.move.path) > 0 {
		s.move.start = now
	}
	return nil
}

type townStore struct {
	vendor *npc
	list   int32
}
type supplyRun struct {
	vendor          *npc
	bookTeacher     *npc
	field           point
	cart            [2]offer
	out, back       townLeg
	qaRemote        bool
	qaReturnBlocked bool
	budget          int32
}

// Only buy charges that the equipped weapon and the hunting rotation can use.
func (s *play) huntShotKind() int {
	if s.bartzShotsEnabled() {
		return s.shotPouch().kind
	}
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
	if k == 0 || d.shot() != k || d.shotSkill <= 0 || !d.stackable || id >= 6535 && id <= 6540 {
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
	if s.bartzShotsEnabled() {
		return s.bartzShots(now)
	}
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
// Reserve a potion first, then whole charges within the remaining budget.
func (s *play) stockCart(items []offer, k int, shots bool) [2]offer {
	return s.budgetCart(items, k, shots, s.supplyBudget(shots))
}
func (s *play) supplyBudget(shots bool) int32 {
	budget := s.stockBudget()
	if shots && s.bartzShotsEnabled() {
		if !s.stockReady(s.commandTime()) {
			return 0
		}
		budget = min(budget, s.count(57)-s.shotReserve())
	}
	return budget
}
func (s *play) budgetCart(items []offer, k int, shots bool, budget int32) [2]offer {
	var cart [2]offer
	if budget <= 0 {
		return cart
	}
	for _, v := range items {
		if v.price <= 0 {
			continue
		}
		if count := s.potionOrder(v, budget); count > 0 {
			v.count = count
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
		packs := min(s.shotUse[k].packs(), (budget-cart[0].price*cart[0].count)/v.price/cost)
		if s.bartzShotsEnabled() {
			packs = s.pouchOrder(v, k, budget-cart[0].price*cart[0].count) / cost
		}
		if packs <= 0 {
			cart[1] = offer{}
		} else {
			cart[1].count = packs * cost
		}
	}
	if cart != [2]offer{} && (s.bartzStock() || s.bartzShotsEnabled() || s.qaPilot) && !s.fitsStock(cart) {
		if s.qaPilot {
			return s.qaFitCart(cart, k)
		}
		return [2]offer{}
	}
	return cart
}
func (s *play) townSupplies(m *courseMap) courseStep {
	if len(m.stores) == 0 || s.count(57) < 10 {
		return courseStep{}
	}
	from := position(s.selected)
	k := s.huntShotKind()
	shots := s.needsCharges(k)
	minStock := int32(1)
	if s.bartzStock() {
		minStock = 5
	}
	if !shots && (s.count(1060) >= minStock || !s.potion.next.IsZero()) {
		return courseStep{}
	}
	var best courseStep
	budget := s.supplyBudget(shots)
	if budget <= 0 {
		return courseStep{}
	}
	now := s.commandTime()
	bestCount, bestScore := 0, 0.0
	for _, shop := range m.stores {
		to := shop.vendor.location()
		walk := distance3(from, to)
		if walk > 12000 {
			continue
		}
		items := s.game.buyOffers(shop.vendor, shop.list)
		direct := townLeg{seconds: walk / float64(s.speed())}
		out := m.townLeg(s, from, to, budget, now)
		back := m.townLeg(s, to, from, budget, now)
		for _, legs := range [4][2]townLeg{{direct, direct}, {out, direct}, {direct, back}, {out, back}} {
			left := budget - legs[0].fare - legs[1].fare
			cart := s.budgetCart(items, k, shots, left)
			if cart == [2]offer{} {
				continue
			}
			// Prefer a complete shopping list, then compare the same
			// projected consumption at both stores, including both fares.
			count := 0
			score := legs[0].seconds + legs[1].seconds + float64(budget-left)
			if cart[0].count > 0 {
				count++
				score += float64(cart[0].price * cart[0].count)
			}
			if v := cart[1]; v.count > 0 {
				count++
				full := float64(s.shotCost(s.game.defs[v.id])) * float64(s.shotUse[k].packs())
				if s.bartzShotsEnabled() {
					full = float64(3000 - s.shotPouch().stock)
				}
				score += full * float64(v.price)
				score += (legs[0].seconds + legs[1].seconds) * (full/float64(v.count) - 1)
			}
			if count < bestCount || count == bestCount && (score > bestScore || score == bestScore && (shop.vendor.id > best.restock.vendor.id || shop.vendor.id == best.restock.vendor.id && shop.list >= best.list)) {
				continue
			}
			bestCount, bestScore = count, score
			best = courseStep{npc: shop.vendor.data.ID, list: shop.list, restock: &supplyRun{vendor: shop.vendor, field: from, cart: cart, out: legs[0], back: legs[1], budget: left}}
		}
	}
	return best
}
func (s *play) buyStock(n *npc, step courseStep) error {
	run := step.restock
	if n != run.vendor || s.merchant != n.id || s.selling || s.shop != step.list {
		return nil
	}
	if !s.qaPilot && step.buy.id == 1097 {
		if !s.knightBookOrder(n, step, s.commandTime()) {
			return nil
		}
		return s.process(s.ctx, packet{0x1f}.ints(step.list, 1, 1097, 1))
	}
	if s.qaPilot && step.buy.id != 0 {
		if step.buy.id == 1785 {
			if !s.qaOreOrder(n, step) {
				return nil
			}
			return s.process(s.ctx, packet{0x1f}.ints(step.list, 1, 1785, step.buy.count))
		}
		if step.buy.id == 736 {
			if !s.qaScrollOrder(n, step, s.commandTime()) {
				return nil
			}
			return s.process(s.ctx, packet{0x1f}.ints(step.list, 1, 736, 1))
		}
		if qaSpellbook(step.buy.id) {
			if !s.qaBookOrder(n, step, s.commandTime()) {
				return nil
			}
			return s.process(s.ctx, packet{0x1f}.ints(step.list, 1, step.buy.id, 1))
		}
		return s.buyQAOutfit(n, step)
	}
	k := s.huntShotKind()
	available := s.count(57) - run.back.fare
	if s.bartzStock() {
		if !s.stockReady(s.commandTime()) {
			return nil
		}
		available -= stockReserve(s.base().level)
	}
	shots := s.needsCharges(k)
	if shots && s.bartzShotsEnabled() {
		if !s.stockReady(s.commandTime()) {
			return nil
		}
		available = min(available, s.count(57)-run.back.fare-s.shotReserve())
	}
	// The original quote includes both fares. A later debit may make
	// its cash allowance too high even when the reserve still fits.
	if s.qaPilot {
		cash, out, back := int64(s.count(57)), int64(run.out.fare), int64(run.back.fare)
		if out < 0 || back < 0 {
			return nil
		}
		limit := (cash+out)/10 - out - back
		if limit <= 0 {
			return nil
		}
		available = min(available, int32(limit))
	}
	if current := s.budgetCart(s.offers(n), k, shots, min(available, run.budget)); current != run.cart {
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
