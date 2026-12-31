package interlude

import (
	"slices"
	"time"
)

// NORMAL rows in town/30059.xml, 30080.xml and 30836.xml. Infer the
// remaining leg from the last committed position, never a paid-leg flag.
var qaLakinGates = [...]struct {
	id     int32
	at, to point
	fee    int32
}{
	{30059, point{15631, 142885, -2704}, point{83336, 147972, -3404}, 6800},
	{30080, point{83396, 147904, -3404}, point{105918, 109759, -3170}, 4400},
	{30836, point{105888, 109808, -3216}, point{117110, 76883, -2670}, 3400},
}

// Hunters Village to the northernmost Lakin in Others/23_20.xml.
var qaLakinRoad = [...]point{{117112, 76888, -2688}, {118232, 75448, -2656}, {118392, 73688, -2296}, {118712, 71928, -2624}, {119832, 70488, -2952}, {121592, 70488, -2888}, {123192, 70968, -2880}, {124472, 72088, -2864}, {124952, 72888, -2880}, {126232, 74168, -2824}, {126232, 75928, -2288}, {126232, 77688, -2176}, {125752, 77848, -2416}, {124472, 76568, -2504}, {124312, 76568, -2504}, {123832, 78008, -1992}, {123512, 79288, -2168}, {122552, 80728, -2416}, {122392, 81048, -2552}}

func (t *huntingParty) qaLakinTarget(s *play, now time.Time) *npc {
	level := s.base().level
	if level < 43 || level > 47 || t.qaSmithMaterial() != 883 || !slices.Contains(t.campus.drops[883], int32(20604)) {
		return nil
	}
	end := qaLakinRoad[len(qaLakinRoad)-1]
	for _, n := range t.campus.byID[20604] {
		if !huntSpawn(n) || n.data.Level != 44 || n.point != (point{122357, 81109, -2583}) || !t.qaFreeSource(n, now) {
			continue
		}
		at := n.location()
		skip, retry := s.qaTravel.fieldFailure(at, now)
		if !skip && !retry && absDelta(end.z, at.z) <= 64 && distance3(end, at) <= 900 && s.game.geo.canSeeTarget(end, at) && s.game.geo.canMoveToTarget(end, at, geoPolicy{}) {
			return n
		}
	}
	return nil
}

func (t *huntingParty) qaFreeSource(n *npc, now time.Time) bool {
	if owner := t.claims[n]; owner != nil && owner != t || t.response.avoid(n, now) {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hp > 0 && len(n.hate) == 0 && n.scriptedHate == 0
}

func (t *huntingParty) qaLakinVendor(s *play, need int32) (townStore, offer) {
	var best qaOutfit
	for _, shop := range t.campus.stores {
		n := shop.vendor
		if n == nil || n.data == nil || n.data.ID != 30301 && n.data.ID != 31669 || shop.list != n.data.ID*100 || distance3(qaLakinRoad[0], n.location()) > 2500 {
			continue
		}
		v := qaOutfit{shop, s.qaLocalOffer(shop, 1785, need)}
		if v.price > 0 && (best.vendor == nil || v.price < best.price || v.price == best.price && v.before(best)) {
			best = v
		}
	}
	return best.townStore, best.offer
}

// Reserve undiscounted later legs across the end of a discount window.
// Soul Ore has to fit the ordinary 10% stock budget on arrival.
func (t *huntingParty) qaLakinFare(s *play, start int, now time.Time) (*npc, int) {
	g := s.game.geo
	var first *npc
	var index, reserve int32
	for i := len(qaLakinGates) - 1; i >= start; i-- {
		leg := qaLakinGates[i]
		row := s.qaMaterialGate(leg.id, leg.to, leg.fee, reserve, now)
		if row < 0 {
			return nil, -1
		}
		var gate *npc
		for _, n := range t.campus.byID[leg.id] {
			if n.data.Type == "Teleporter" && distance3(leg.at, n.location()) < 80 && (hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports") || hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports NORMAL")) {
				gate = n
				break
			}
		}
		if gate == nil {
			return nil, -1
		}
		if first != nil && (distance3(leg.to, first.location()) > 165 || !g.canSeeTarget(leg.to, first.location())) {
			return nil, -1
		}
		first, index = gate, int32(row)
		if i != start {
			reserve += leg.fee
		} else {
			reserve += s.game.gates[leg.id][row].cost(s.base().level, now)
		}
	}
	if need := 15 - s.count(1785); need > 0 {
		_, v := t.qaLakinVendor(s, need)
		left := s.count(57) - reserve
		budget := left / 10
		if s.bartzStock() {
			budget = min(budget, left-stockReserve(s.base().level))
		}
		if s.bartzShotsEnabled() {
			budget = min(budget, left-s.shotReserve())
		}
		if v.price <= 0 || v.price > budget/need {
			return nil, -1
		}
	}
	return first, int(index)
}

func (t *huntingParty) qaLakinPulse(s *play, now time.Time) (bool, error) {
	q, g, from := &s.qaTravel, s.game.geo, position(s.selected)
	for i, leg := range qaLakinGates {
		if distance3(from, leg.at) > 1200 {
			continue
		}
		if now.Before(q.lakinRetry) || s.qaHunting(now) || t.qaLakinTarget(s, now) == nil {
			return false, nil
		}
		n, index := t.qaLakinFare(s, i, now)
		if n == nil {
			return false, nil
		}
		road := qaLakinRoad
		if !g.qaRoadOpen(road[:]) {
			return false, nil
		}
		slices.Reverse(road[:])
		if !g.qaRoadOpen(road[:]) {
			return false, nil
		}
		busy, err := s.qaMaterialVisit(n, index, now)
		if distance3(position(s.selected), leg.to) < 100 {
			q.lakinHome, q.lakinField = false, false
			q.lakinWait = time.Time{}
			t.fieldLevel = 0
		}
		return busy, err
	}
	if from.x < 116800 || from.x > 127000 || from.y < 70000 || from.y > 82000 || from.z < -3400 || from.z > -1700 {
		return false, nil
	}
	road := qaLakinRoad
	target := t.qaLakinTarget(s, now)
	// Do not walk back across the valley on every ordinary miss.
	// The CT0 respawn delay is 25s. Allow one local search window,
	// still yielding to normal hunting, before giving up this field.
	if target == nil && !q.lakinHome && q.lakinField && distance3(from, road[len(road)-1]) <= 1200 && t.qaSmithMaterial() == 883 {
		if q.lakinWait.IsZero() {
			q.lakinWait = now.Add(35 * time.Second)
		}
		if now.Before(q.lakinWait) {
			t.home, t.fieldFrom = road[len(road)-1], from
			t.fieldLevel, t.fieldFound, t.nextField = s.base().level, true, q.lakinWait
			return false, nil
		}
	}
	if target == nil || q.lakinHome {
		if !q.lakinHome && !slices.Contains(s.botBook, int32(21)) {
			return false, nil
		}
		if distance3(from, road[0]) < 170 {
			if q.lakinHome {
				q.lakinHome, q.lakinField = false, false
				q.lakinWait = time.Time{}
				q.lakinRetry = now.Add(qaInterval)
				t.fieldLevel = 0
			}
			return false, nil
		}
		slices.Reverse(road[:])
		if distance3(from, road[0]) > 96 && distance3(from, road[0]) <= 900 && absDelta(from.z, road[0].z) <= 64 && g.qaRoadIndex(from, road[:]) < 1 && g.qaWalkSegment(from, road[0]) {
			q.lakinHome = true
			return s.qaMaterialMove(road[0], now)
		}
	} else {
		if now.Before(q.lakinRetry) {
			return false, nil
		}
		if s.qaSmithSource(t.campus, target, 883, now) {
			q.lakinField = true
			q.lakinWait = time.Time{}
			t.home, t.fieldFrom = target.location(), from
			t.fieldLevel, t.fieldFound, t.nextField = s.base().level, true, now.Add(10*time.Second)
			return false, nil
		}
		if distance3(from, road[len(road)-1]) < 10 {
			q.lakinHome = true
			return false, nil
		}
	}
	to, ok := g.qaMaterialTurn(from, road[:])
	if !ok {
		return false, nil
	}
	q.lakinHome = target == nil || q.lakinHome
	return s.qaMaterialMove(to, now)
}
