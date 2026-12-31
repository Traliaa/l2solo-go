package interlude

import "time"

type qaShopRun struct {
	npc, list       int32
	trips, failures int
	result          string
	xp              int64
	until           time.Time
	remoteUntil     time.Time
}

func (q *qaShopRun) begin(step courseStep) {
	q.trips++
	q.npc, q.list, q.result = step.npc, step.list, "outbound"
}

func (s *play) shopCounts(step courseStep) [2]int32 {
	var counts [2]int32
	for i, v := range step.restock.cart {
		if v.count > 0 {
			counts[i] = s.count(v.id)
		}
	}
	return counts
}

// A nil command error also covers a declined purchase or stale store menu.
func (q *qaShopRun) finishVisit(s *play, step courseStep, before [2]int32) {
	q.result = "no_gain"
	if s.selected == nil {
		return
	}
	after := s.shopCounts(step)
	for i, v := range step.restock.cart {
		if v.count > 0 && after[i] > before[i] {
			q.result = "received"
			return
		}
	}
	if s.qaMiss != nil {
		q.result = "missing_bypass"
	} else if s.merchant != step.restock.vendor.id || s.selling || s.shop != step.list {
		q.result = "menu_unavailable"
	}
}

func (q *qaShopRun) returned(now time.Time, xp int64, back bool) {
	if !back {
		q.result = "interrupted"
	}
	if q.result == "received" {
		return
	}
	q.failures++
	q.xp, q.until = xp, now.Add(5*time.Minute)
}
func (q qaShopRun) blocked(now time.Time, xp int64) bool { return xp == q.xp && now.Before(q.until) }

// Papuma's XML spawn can be separated from the lower shop floor by a
// blocked edge. Only quote the surveyed Tamil–Pele route for a starter
// orc without usable shots. Reserve a way back via Bilia before departure.
func (s *play) qaOrcStock(m *courseMap, now time.Time) courseStep {
	if !s.qaPilot || !s.worldBot || s.game.server.ID != 1 || !s.ownsCharacter() || s.selected.ClassID != 44 || s.game.geo == nil || len(m.byID[30561]) == 0 || now.Before(s.qaShop.remoteUntil) {
		return courseStep{}
	}
	from := position(s.selected)
	near := false
	for _, n := range m.byID[30561] {
		if distance3(from, n.location()) <= 12000 {
			near = true
			break
		}
	}
	if !near {
		return courseStep{}
	}
	// The alternative trip requires charges, so quote the same cash reserve as checkout.
	kind, budget := s.huntShotKind(), s.supplyBudget(true)
	if budget <= 0 || s.shots.loaded[kind] != 0 || s.ownedCharge(kind) != 0 {
		return courseStep{}
	}
	for _, shop := range m.stores {
		n := shop.vendor
		if n.data.ID != 31952 || shop.list != 3195201 {
			continue
		}
		to := n.location()
		out := m.townLeg(s, from, to, budget, now)
		if out.gate == nil || out.gate.data.ID != 30576 || now.Before(s.qaTravel.gateRetry[out.gate]) || distance3(from, out.gate.location())+distance3(out.landing, to) > 12000 {
			continue
		}
		back := m.townLeg(s, to, from, budget-out.fare, now)
		if back.gate == nil || back.gate.data.ID != 31964 || back.landing != qaOrcLanding || now.Before(s.qaTravel.gateRetry[back.gate]) || distance3(to, back.gate.location())+distance3(back.landing, from) > 12000 {
			continue
		}
		left := budget - out.fare - back.fare
		cart := s.budgetCart(s.game.buyOffers(n, shop.list), kind, true, left)
		if cart[1].count == 0 {
			continue
		}
		return courseStep{npc: n.data.ID, list: shop.list, restock: &supplyRun{qaRemote: true, vendor: n, field: from, cart: cart, budget: left, out: out, back: back}}
	}
	return courseStep{}
}

// Requote before sending the normal gate commands. At the merchant the
// existing buyStock checks the live menu, purse and cart a second time.
func (s *play) qaQuoteValid(m *courseMap, step courseStep, now time.Time) bool {
	q := s.qaOrcStock(m, now).restock
	r := step.restock
	sameFlight := func(a, b townLeg) bool {
		return a.gate == b.gate && a.index == b.index && a.landing == b.landing && a.fare == b.fare
	}
	return q != nil && r != nil && q.vendor == r.vendor && q.cart == r.cart && sameFlight(q.out, r.out) && sameFlight(q.back, r.back)
}

var qaOrcLanding = point{-45158, -112583, -236}

// CT0 shop exit and stairs. A direct click from the counter hits the wall.
var qaBiliaExit = [...]point{
	{85896, -141192, -1528}, {85896, -140984, -1528}, {85848, -140920, -1536},
	{85736, -140904, -1536}, {85528, -141016, -1536}, {85256, -141752, -1536},
	{85256, -141800, -1536}, {86296, -142616, -1329}, {86936, -142872, -1336}, {86952, -143256, -1288},
}

func (r *supplyRun) qaHome(from point) bool {
	return distance3(from, qaOrcLanding) <= 220 || distance3(from, r.field) <= 12000
}

func (t *huntingParty) qaReturnViaBilia(now time.Time, r *supplyRun) (bool, error) {
	s := t.trip.actor
	from := position(s.selected)
	// A saved errand lacks a fare quote. On readmission only a free
	// crossing is authorised. Never infer a new budget from the purse.
	leg := t.campus.townLeg(s, from, qaOrcLanding, min(r.back.fare, s.count(57)), now)
	gate := leg.gate
	if gate == nil || gate.data.ID != 31964 || leg.landing != qaOrcLanding || distance3(from, gate.location()) > 12000 || now.Before(s.qaTravel.gateRetry[gate]) {
		return t.qaLeaveTown(now, "return_route_lost")
	}
	if s.qaTravel.stalled(now, from, gate.location()) {
		return t.qaLeaveTown(now, "return_no_approach")
	}
	if distance3(from, gate.location()) <= 220 && s.game.geo.canSeeTarget(from, gate.location()) {
		if s.visible[gate.id] != gate || s.game.gates[31964][leg.index].cost(s.base().level, time.Now()) > leg.fare {
			return t.qaLeaveTown(now, "return_gate_unavailable")
		}
		if err := s.visitGate(gate, leg.index, now); err != nil {
			return true, err
		}
		if distance3(position(s.selected), leg.landing) > 220 {
			return t.qaLeaveTown(now, "return_declined")
		}
		return t.qaLeaveTown(now, "")
	}
	retry := s.huntWalk.retry
	if via, ok := s.game.geo.qaRouteTurn(from, qaBiliaExit[:]); ok {
		if err := s.walkCourseLeg(via, now); err != nil {
			return true, err
		}
	} else {
		at, _ := s.qaGateWaypoint(from, gate)
		if err := s.walkCourseLeg(at, now); err != nil {
			return true, err
		}
	}
	if s.huntWalk.retry.After(retry) {
		if len(s.move.path)+len(s.move.remaining) == 0 {
			s.qaTravel.rejected++
		} else {
			s.qaTravel.rejected = 0
		}
	}
	return true, nil
}
