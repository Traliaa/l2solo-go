package interlude

import (
	"fmt"
	"time"
)

// Both traders advertise Soul Ore. Onyx does not sell shots or potions,
// so the ordinary restock index alone cannot locate this mineral trader.
var qaHuntersShops = [...]struct {
	id   int32
	road []point
}{
	{31669, []point{qaLakinRoad[0], {117192, 76088, -2720}, {117352, 75848, -2664}, {117352, 75528, -2648}, {117432, 75528, -2648}, {117512, 75608, -2648}}},
	{30301, []point{qaLakinRoad[0], {117272, 75928, -2688}, {117352, 75848, -2664}, {117112, 75448, -2664}, {116392, 75128, -2592}, {116392, 75048, -2584}, {116552, 74888, -2584}}},
}

func (t *huntingParty) qaLakinVendor(s *play, need int32) (townStore, offer, []point) {
	var best townStore
	var price offer
	var road []point
	g := s.game.geo
	for _, route := range qaHuntersShops {
		for _, n := range t.campus.byID[route.id] {
			if n == nil || n.data == nil || n.data.ID != route.id || n.data.Type != "Merchant" {
				continue
			}
			shop := townStore{n, route.id * 100}
			v := s.qaLocalOffer(shop, 1785, need)
			if v.price <= 0 || price.price > 0 && v.price >= price.price {
				continue
			}
			at := route.road[len(route.road)-1]
			if distance3(at, n.location()) > 210 || !g.canSeeTarget(at, n.location()) || !g.qaRoadOpen(route.road) {
				continue
			}
			best, price, road = shop, v, route.road
		}
	}
	return best, price, road
}

// No separate purchase implementation: visitCourse opens the advertised
// list and qaOreOrder checks quantity, price, budget and capacity again.
func (t *huntingParty) qaHuntersOre(s *play, now time.Time) (bool, error) {
	from := position(s.selected)
	if s.count(1459) < 1 || distance3(from, qaLakinRoad[0]) > 2500 {
		return false, nil
	}
	r, _, need := s.qaShotPlan()
	if r.ID != 21 || need <= 0 {
		return false, nil
	}
	shop, _, road := t.qaLakinVendor(s, need)
	if shop.vendor == nil {
		return false, nil
	}
	step := s.qaLocalTrip(&courseMap{stores: []townStore{shop}}, 1785, need, s.supplyBudget(true))
	if step.restock == nil {
		return false, nil
	}
	n := shop.vendor
	if distance3(from, n.location()) <= 220 && s.visible[n.id] == n && s.game.geo.canSeeTarget(from, n.location()) {
		step.commands = []string{fmt.Sprintf("npc_%d_Buy %d", n.id, step.list)}
		s.qaTravel.crumaRetry = now.Add(10 * time.Second)
		return true, s.visitCourse(n, step, now)
	}
	to, ok := s.game.geo.qaMaterialTurn(from, road)
	if !ok {
		return false, nil
	}
	return s.qaMaterialMove(to, now)
}
