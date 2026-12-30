package interlude

import (
	"math"
	"strings"
	"time"
)

type peerOffer struct {
	recipe              int32
	buyer, seller       *play
	object, item, price int32
	gain                int64
	distance            float64
	qty                 int32
	giran               bool
}

// PeerMarket.free / FaceTrade.capable. CT0 world bots use the same
// gatekeeper town radius as the existing bazaar. Never approach a player.
func (t *worldTrio) peerFree(s *play, now time.Time) bool {
	if s == nil || s.game != t.g || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() || !s.actor.mapBot ||
		!strings.HasPrefix(s.user, "world1_trio_") && !strings.HasPrefix(s.user, "w1_starter_") ||
		!s.marketReady(now) || s.health <= s.base().hp*.55 || s.actor.pendingInvite.Load() || s.mount != 0 ||
		s.managing || s.storeMenu != 0 || s.store != nil || s.bazaar.visit != nil || s.errand != nil ||
		s.qaPair.restore.ObjectID != 0 || s.inSiege(s.battlefield) || !t.campus.town(position(s.selected)) {
		return false
	}
	return true
}

func peerNear(s, b *play) bool {
	if s == b || s.user == b.user || s.actor.id == b.actor.id ||
		s.peers[b.actor.id].actor != b.actor || b.peers[s.actor.id].actor != s.actor {
		return false
	}
	a, z := position(s.selected), position(b.selected)
	return distance3(a, z) <= 150 && s.game.geo.canSeeTarget(a, z) && s.game.geo.canSeeTarget(z, a)
}

// Only ordinary, unequipped NG/D gear may be offered. This check is
// shared by duplicate listings and a single newly manufactured item.
func (t *worldTrio) peerGearAllowed(s *play, v held, now time.Time) bool {
	d, id := v.def, v.ItemID
	return v.ObjectID > 0 && v.CharacterID == s.actor.id && v.EquippedSlot < 0 && v.Quantity == 1 && v.EnchantLevel == 0 &&
		id > 0 && id != 57 && (id < 3026 || id > 3029) && id != 4665 && (id < 6656 || id > 6662) && id != 8191 &&
		qaGearGrade(d) && wearableGrade(d.grade, 20) && d.price >= 2 && d.price <= 50000 && !d.temporary &&
		!d.noDrop && !d.noSale && !d.noDestroy && !d.noTrade && d.handler == "" && d.etcType == "" && d.potion == nil &&
		!d.arrow && !d.sigil && d.petLevel == 0 && d.weight >= 0 && !t.campus.ingredients[id] &&
		!now.Before(t.peerTrade.bought[[2]int32{s.actor.id, id}]) && s.marketItem(v.ObjectID, 1, 0) != nil
}

// GearItem.loose/spare. Only ordinary duplicated NG/D gear is offered.
// Retain a spare in the bag, or both halves of a paired accessory.
func (t *worldTrio) peerLots(s *play, now time.Time) []held {
	copies := make(map[int32]int)
	var lots []held
	for _, v := range s.bag() {
		d, id := v.def, v.ItemID
		if !t.peerGearAllowed(s, v, now) {
			continue
		}
		copies[id]++
		keep := 1
		if d.mask == 6 || d.mask == 48 {
			keep = 2
		}
		if copies[id] == keep+1 {
			lots = append(lots, v)
		}
	}
	return lots
}

// PeerMarket.offer. Adapt PriceBook's basis-point scaling to an 80%
// starting quote, above NPC resale and below reference. An indexed NPC
// listing cheaper than that wins instead of inviting arbitrage.
func (t *worldTrio) peerPrice(v held) int32 {
	price := int32((bartzGearValue(&v)*8000 + 5000) / 10000)
	if price <= v.def.price/2 {
		return 0
	}
	for _, offer := range t.campus.vendors {
		if offer.id == v.ItemID && offer.price > 0 && offer.price < price {
			return 0
		}
	}
	return price
}

func peerBid(b *play, v held, price int32) int64 {
	if price <= 0 || b.count(v.ItemID) != 0 || !bartzSuitable(classFamily(b.selected.ClassID), v.def) ||
		!wearableGrade(v.def.grade, b.base().level) || price > b.count(57)-5000 || price > b.kitBudget() || b.gearUpgrade() != 0 {
		return 0
	}
	slots, weight := b.kitRoom()
	if slots <= 1 || int64(v.def.weight) >= weight {
		return 0
	}
	return b.candidateScore()(v.ItemID)
}

func (t *worldTrio) peerPool(now time.Time) []*play {
	var pool []*play
	n, start := len(t.parties), t.peerTrade.turn
	for i := range min(n, 80) {
		p := t.parties[(start+i)%n]
		// If we circle back in one pulse, still rotate past the first
		// party so the comparison cap cannot starve the same sellers.
		t.peerTrade.turn = (start + i + 1) % n
		if i+1 == n {
			t.peerTrade.turn = (start + 1) % n
		}
		if p.trip != nil || p.focus != nil || p.raid.travel != nil || t.giranTravelBusy(p) {
			continue
		}
		for _, s := range p.members {
			if t.peerFree(s, now) {
				pool = append(pool, s)
				if len(pool) == 80 {
					return pool
				}
			}
		}
	}
	return pool
}

// One transfer per pulse. Rotate the first party and bound the work
// even in a town containing thousands of idle characters.
func (t *worldTrio) peerBest(now time.Time) peerOffer {
	return t.matchPeers(now, t.peerPool(now))
}

func (t *worldTrio) matchPeers(now time.Time, pool []*play) peerOffer {
	var best peerOffer
	checked, comparisons := 0, 0
	for _, s := range pool {
		for _, v := range t.peerLots(s, now) {
			checked++
			if checked > 260 {
				return best
			}
			price := t.peerPrice(v)
			if price <= 0 || s.count(57) > math.MaxInt32-price {
				continue
			}
			for _, b := range pool {
				if b == s {
					continue
				}
				comparisons++
				if comparisons > 480 {
					return best
				}
				if !peerNear(s, b) {
					continue
				}
				gain := peerBid(b, v, price)
				if gain <= 0 || gain < best.gain {
					continue
				}
				dist := distance3(position(s.selected), position(b.selected))
				if gain == best.gain && (price > best.price || price == best.price && dist >= best.distance) {
					continue
				}
				best = peerOffer{buyer: b, seller: s, object: v.ObjectID, item: v.ItemID, price: price, gain: gain, distance: dist, qty: 1}
			}
		}
	}
	return best
}
