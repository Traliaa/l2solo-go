package interlude

import (
	"fmt"
	"slices"
	"time"
)

func (s *play) qaWantsScroll() bool {
	return s.qaNeedsHolyBook() && !s.qaSavingForTrial() && s.count(736) == 0
}

// Use the advertised Buy list and its taxed price. Match trade's catalog:
// the last available row for an item is the one the server will charge.
func (s *play) qaScrollOffer(shop townStore) offer {
	n := shop.vendor
	if n == nil || n.data == nil || n.data.Type != "Merchant" ||
		!slices.Contains(s.game.shops[shop.list].NPCs, n.data.ID) ||
		!hasBypass(n.data.pages[0], fmt.Sprintf("npc_%%objectId%%_Buy %d", shop.list)) {
		return offer{}
	}
	d := s.game.defs[736]
	if !d.stackable || d.handler != "ItemSkills" || d.shotSkill != 2013 || d.shotLevel != 1 {
		return offer{}
	}
	var scroll offer
	for _, v := range s.game.buyOffers(n, shop.list) {
		if v.id == 736 {
			scroll = v
			scroll.count = 1
		}
	}
	return scroll
}

func (s *play) qaScrollTrip(m *courseMap, now time.Time) courseStep {
	if m == nil || !s.qaWantsScroll() {
		return courseStep{}
	}
	budget := s.qaBookBudget(now, 0)
	if budget <= 0 {
		return courseStep{}
	}
	from := position(s.selected)
	var best qaOutfit
	var distance float64
	// The course map has already filtered town stores by merchant floor.
	for _, shop := range m.stores {
		if shop.vendor == nil {
			continue
		}
		d := distance3(from, shop.vendor.location())
		if d > 12000 {
			continue
		}
		v := qaOutfit{shop, s.qaScrollOffer(shop)}
		if v.price <= 0 || v.price > budget || best.vendor != nil &&
			(v.price > best.price || v.price == best.price && (d > distance || d == distance && !v.before(best))) {
			continue
		}
		best, distance = v, d
	}
	cart := [2]offer{best.offer}
	if best.vendor == nil || !s.fitsStock(cart) {
		return courseStep{}
	}
	return courseStep{npc: best.vendor.data.ID, list: best.list, buy: best.offer,
		restock: &supplyRun{vendor: best.vendor, field: from, cart: cart, budget: budget}}
}

func (s *play) qaScrollOrder(n *npc, step courseStep, now time.Time) bool {
	v, run := step.buy, step.restock
	return run != nil && n != nil && n.data != nil && run.vendor == n && step.npc == n.data.ID &&
		s.visible[n.id] == n && s.merchant == n.id && !s.selling && s.shop == step.list &&
		v.id == 736 && v.count == 1 && v.price > 0 && v.price <= run.budget && run.cart == [2]offer{v} &&
		s.qaWantsScroll() && v.price <= s.qaBookBudget(now, run.back.fare) && s.fitsStock(run.cart) &&
		s.qaScrollOffer(townStore{n, step.list}) == v
}
