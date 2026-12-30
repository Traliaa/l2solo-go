package interlude

import (
	"math"
	"os"
	"time"
)

// HealthStock supplies the policy. CT0 resolves the lesser potion (1060)
// and its own effect (2031) through the normal shop and item handlers.
func (s *play) bartzStock() bool {
	return s.worldBot && os.Getenv("L2SOLO_BARTZ_STOCK") == "1"
}

func (s *play) stockReady(now time.Time) bool {
	return s.ownsCharacter() && s.actor.match.Load() == nil && !s.controlled(now, false) &&
		s.store == nil && s.stall == nil && s.bazaar.visit == nil && s.fishingSession == nil
}

// Keep CT0's stricter 10% trip cap (HealthStock allows 1/8), including
// shots, tax and fares. Recheck the reserve after travelling to the shop.
func (s *play) stockBudget() int32 {
	money := s.count(57)
	if !s.bartzStock() {
		return money / 10
	}
	if !s.stockReady(s.commandTime()) {
		return 0
	}
	return min(money/10, max(0, money-stockReserve(s.base().level)))
}

func stockReserve(level int32) int32 { return max(5000, level*300) }

func (s *play) potionOrder(v offer, budget int32) int32 {
	if v.id != 1060 || v.price <= 0 || v.price > budget {
		return 0
	}
	if !s.bartzStock() {
		if s.canBuySupply(v) {
			return 1
		}
		return 0
	}
	d := s.game.defs[v.id]
	stock := s.count(v.id)
	if stock >= 5 || !s.potion.next.IsZero() || d.potion == nil || !d.stackable {
		return 0
	}
	count := min(50-stock, budget/v.price)
	// A partial refill below the threshold would trigger another trip.
	if stock+count < 5 {
		return 0
	}
	return count
}

// Check the whole order against the merchant's limits before setting out.
// The merchant repeats these checks at the actual purchase.
func (s *play) fitsStock(cart [2]offer) bool {
	slots := len(s.bag())
	limit := 80
	if dwarfCraftLimit(s.selected.ClassID) > 0 {
		limit = 100
	}
	remaining := int64(s.base().maxLoad)
	for _, v := range s.bag() {
		remaining -= int64(v.Quantity) * int64(v.def.weight)
	}
	for _, v := range cart {
		if v.count == 0 {
			continue
		}
		if stack := s.receivingStack(v.id); stack == nil {
			slots++
		} else if stack.Quantity > math.MaxInt32-v.count {
			return false
		}
		remaining -= int64(v.count) * int64(s.game.defs[v.id].weight)
	}
	return slots <= limit && remaining >= 0
}
