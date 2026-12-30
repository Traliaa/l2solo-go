package interlude

import (
	"fmt"
	"math"
	"os"
	"slices"
	"time"
)

// RaidKit.stock, limited to a real merchant within interaction range.
// One CT0 order per buyer. Count only usable stacks of the correct grade.
type raidCart struct {
	vendor *npc
	list   int32
	items  [3]offer // potion, shots, arrows
	lines  int
	total  int64
}

func (s *play) raidOrder(n *npc, list int32, offers []offer) raidCart {
	var cart raidCart
	if len(offers) > 1900 {
		return cart
	}
	budget := min(s.count(57)/10, s.count(57)-max(stockReserve(s.base().level), 12000))
	if budget <= 0 {
		return cart
	}
	pouch := s.shotPouch()
	var bow bool
	var grade string
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 {
			bow, grade = v.def.bow, v.def.grade
			break
		}
	}
	if pouch.cost <= 0 || pouch.cost > 60 || !wearableGrade(grade, s.base().level) {
		return cart
	}
	charges, arrows := int32(0), int32(0)
	if id := s.shots.loaded[pouch.kind]; id > 0 && s.usableCharge(id, pouch.kind) == pouch.cost {
		charges++
	}
	for _, v := range s.bag() {
		if v.Quantity <= 0 {
			continue
		}
		if v.EquippedSlot < 0 && s.usableCharge(v.ItemID, pouch.kind) == pouch.cost {
			charges += min(50-charges, v.Quantity/pouch.cost)
		}
		if bow && v.def.arrow && v.def.grade == grade && (v.EquippedSlot < 0 || v.EquippedSlot == 8) {
			arrows += min(50-arrows, v.Quantity)
		}
	}
	// Match the merchant's last listing for duplicate IDs.
	seen := map[int32]bool{}
	for i := len(offers) - 1; i >= 0; i-- {
		v := offers[i]
		if seen[v.id] {
			continue
		}
		seen[v.id] = true
		d := s.game.defs[v.id]
		if v.price <= 0 || !d.stackable || d.weight < 0 {
			continue
		}
		var line int
		switch {
		case v.id == 1060 && d.potion != nil && d.potion.Power > 0:
			if s.count(v.id) > 0 || !s.potion.next.IsZero() {
				continue
			}
			v.count = 5
		case charges < 5 && s.usableCharge(v.id, pouch.kind) == pouch.cost:
			line = 1
			v.count = (50-charges)*pouch.cost - s.count(v.id)%pouch.cost
		case bow && arrows < 5 && d.arrow && d.grade == grade:
			line = 2
			v.count = 50 - arrows
		default:
			continue
		}
		old := cart.items[line]
		if old.id == 0 || v.price < old.price || v.price == old.price && v.id < old.id {
			cart.items[line] = v
		}
	}
	slots := len(s.bag())
	limit := 80
	if dwarfCraftLimit(s.selected.ClassID) > 0 {
		limit = 100
	}
	left := int64(s.base().maxLoad)
	for _, v := range s.bag() {
		left -= int64(v.Quantity) * int64(v.def.weight)
	}
	for _, v := range cart.items {
		if v.count == 0 {
			continue
		}
		cart.lines++
		cart.total += int64(v.price) * int64(v.count)
		left -= int64(v.count) * int64(s.game.defs[v.id].weight)
		if stack := s.receivingStack(v.id); stack == nil {
			slots++
		} else if stack.Quantity > math.MaxInt32-v.count {
			return raidCart{}
		}
	}
	if cart.lines == 0 || cart.total > int64(budget) || left < 0 || slots > limit {
		return raidCart{}
	}
	cart.vendor, cart.list = n, list
	return cart
}

func (s *play) raidMerchant() raidCart {
	var best raidCart
	from := position(s.selected)
	for _, n := range s.visible {
		if n == nil || n.data == nil || n.data.Type != "Merchant" || n.monster() {
			continue
		}
		at := n.location()
		if distance3(from, at) > 160 || !s.game.geo.canSeeTarget(from, at) || !s.game.geo.canMoveToTarget(from, at, geoPolicy{}) {
			continue
		}
		for list, shop := range s.game.shops {
			if !slices.Contains(shop.NPCs, n.data.ID) || !hasBypass(n.data.pages[0], fmt.Sprintf("npc_%%objectId%%_Buy %d", list)) {
				continue
			}
			c := s.raidOrder(n, list, s.game.buyOffers(n, list))
			if c.lines == 0 {
				continue
			}
			if c.lines > best.lines || c.lines == best.lines && (c.total < best.total || c.total == best.total && (n.id < best.vendor.id || n.id == best.vendor.id && list < best.list)) {
				best = c
			}
		}
	}
	return best
}

func (s *play) buyRaidSupplies(now time.Time) error {
	if !s.stockReady(now) || len(s.pending) > 0 {
		return nil
	}
	c := s.raidMerchant()
	n := c.vendor
	if n == nil {
		return nil
	}
	cmd := fmt.Sprintf("npc_%d_Buy %d", n.id, c.list)
	if err := s.visitCourse(n, dialog(n.data.ID, cmd), now); err != nil {
		return err
	}
	if s.serviceNPC() != n || s.merchant != n.id || s.selling || s.shop != c.list || !s.stockReady(now) || s.raidOrder(n, c.list, s.offers(n)) != c {
		return nil
	}
	b := packet{0x1f}.ints(c.list, int32(c.lines))
	for _, v := range c.items {
		if v.count > 0 {
			b = b.ints(v.id, v.count)
		}
	}
	return s.processAt(s.ctx, b, now)
}

func (w *worldTrio) bartzRaidBuy(now time.Time) error {
	if w.qa || w.g == nil || w.g.server.ID != 1 || w.g.geo == nil || os.Getenv("L2SOLO_BARTZ_RAID_BUY") != "1" ||
		os.Getenv("L2SOLO_BARTZ_RAID") != "1" && os.Getenv("L2SOLO_BARTZ_MASS") != "1" {
		return nil
	}
	windows := w.raidWindows(now, os.Getenv("L2SOLO_BARTZ_RAID_PLAN") == "1")
	if len(windows) == 0 {
		return nil
	}
	radius := 700.
	if os.Getenv("L2SOLO_BARTZ_RAID_TRAVEL") == "1" {
		radius = 2400
	}
	for _, p := range w.parties {
		if now.Before(p.raid.buyCheck) || w.massBusy(p) {
			continue
		}
		seat, ok := w.raidSeat(p, now, true)
		if !ok || seat.nextRaid(windows, w.claims, radius).boss == nil {
			continue
		}
		p.raid.buyCheck = now.Add(30 * time.Second)
		for _, s := range p.members {
			if err := s.buyRaidSupplies(now); err != nil {
				return err
			}
		}
	}
	return nil
}
