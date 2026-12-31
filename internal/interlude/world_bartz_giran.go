package interlude

import (
	"math"
	"os"
	"time"
)

func bartzGiranEnabled(g *Game) bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_GIRAN") == "1"
}

// GiranMarket.center. peerPool additionally requires an actual nearby
// gatekeeper in the loaded CT0 world. No spawning or teleporting traders.
func giranCenter(p point) bool {
	return distance3(p, point{82000, 148600, -3464}) <= 2100
}

func (t *worldTrio) tradeOffer(now time.Time) peerOffer {
	if !bartzGiranEnabled(t.g) {
		return t.peerBest(now)
	}
	var square, outside []*play
	for _, s := range t.peerPool(now) {
		if giranCenter(position(s.selected)) {
			square = append(square, s)
		} else {
			outside = append(outside, s)
		}
	}
	// Share a single worker, alternate first choice, and never let a
	// rejected Giran quote fall through to the flat peer price.
	peer := bartzPeerEnabled(t.g)
	first := t.peerTrade.outsideFirst
	t.peerTrade.outsideFirst = !first
	if peer && first {
		if o := t.matchPeers(now, outside); o.buyer != nil {
			return o
		}
	}
	o := t.giranMatch(square, now)
	if o.buyer == nil && peer && !first {
		return t.matchPeers(now, outside)
	}
	return o
}

type giranKind byte

const (
	giranEquipment giranKind = iota
	giranPotion
	giranSoul
	giranSpirit
)

// Only unenchanted duplicates enter the equipment book. In CT0 the
// template ID then identifies the grade and all transferable properties.
type giranProduct struct {
	id   int32
	kind giranKind
}

type giranLot struct {
	seller  *play
	v       held
	product giranProduct
	qty     int32
}

func (t *worldTrio) giranLots(s *play, now time.Time) []giranLot {
	return t.collectGiranLots(s, now, false)
}

func (t *worldTrio) giranStackAllowed(s *play, v held, now time.Time) bool {
	d, id := v.def, v.ItemID
	return d.stackable && d.category != 3 && d.price > 0 && d.price <= 50000 && d.weight >= 0 && !d.temporary &&
		!d.noDrop && !d.noTrade && !d.noSale && !d.noDestroy && !d.petRestricted && d.petSpecies == "" &&
		v.CharacterID == s.actor.id && v.ObjectID > 0 && v.EquippedSlot < 0 && v.EnchantLevel == 0 &&
		!t.campus.ingredients[id] && !now.Before(t.peerTrade.bought[[2]int32{s.actor.id, id}])
}

func (t *worldTrio) collectGiranLots(s *play, now time.Time, shotTrade bool) []giranLot {
	var lots []giranLot
	for _, v := range t.peerLots(s, now) {
		lots = append(lots, giranLot{s, v, giranProduct{v.ItemID, giranEquipment}, 1})
	}
	for _, v := range s.bag() {
		d, id := v.def, v.ItemID
		if !t.giranStackAllowed(s, v, now) {
			continue
		}
		var kind giranKind
		var qty int32
		switch {
		case id == 1060 && d.potion != nil:
			kind, qty = giranPotion, min(10, v.Quantity-50)
		case id != 57 && d.shot() != 0 && d.shotSkill > 0 && (id < 6535 || id > 6540):
			kind, qty = giranSoul, min(100, v.Quantity-3000)
			if shotTrade {
				qty = t.tradeShotQuantity(s, v)
			}
			if d.shot() == 2 {
				kind = giranSpirit
			}
		default:
			continue
		}
		if qty > 0 && s.marketItem(v.ObjectID, qty, 0) != nil {
			lots = append(lots, giranLot{s, v, giranProduct{id, kind}, qty})
		}
	}
	return lots
}

// A bid is funded by current adena and actual need. Keep complete charges
// and the seller's reserve even when the buyer could afford more.
func (t *worldTrio) giranBid(b *play, l giranLot, price int32, now time.Time) (qty int32, gain int64) {
	id := l.product.id
	if price <= 0 || now.Before(t.peerTrade.bought[[2]int32{b.actor.id, id}]) {
		return 0, 0
	}
	if l.product.kind == giranEquipment {
		gain = peerBid(b, l.v, price)
		if gain <= 0 {
			return 0, 0
		}
		return 1, gain
	}
	budget := min(b.count(57)/10, b.count(57)-5000, b.kitBudget())
	qty = min(l.qty, budget/price)
	if qty <= 0 {
		return 0, 0
	}
	if l.product.kind == giranPotion {
		have := b.count(id)
		if have >= 5 || have+qty < 5 || !b.potion.next.IsZero() {
			return 0, 0
		}
		gain = 5 - int64(have)
	} else {
		p := b.shotPouch()
		if p.preferred != id || p.cost <= 0 || p.cost > qty || p.stock > max(300, p.cost*50) || b.usableCharge(id, p.kind) != p.cost {
			return 0, 0
		}
		qty -= qty % p.cost
		gain = 1
		if p.stock < p.cost {
			gain = 6
		}
	}
	slots, weight := b.kitRoom()
	if slots <= 0 || slots == 1 && b.receivingStack(id) == nil || weight <= int64(l.v.def.weight)*int64(qty) ||
		!b.fitsStock([2]offer{{id: id, count: qty, price: price}}) {
		return 0, 0
	}
	return qty, gain
}

func (t *worldTrio) giranValid(o peerOffer, now time.Time) bool {
	if !bartzGiranEnabled(t.g) || !giranCenter(position(o.seller.selected)) || !giranCenter(position(o.buyer.selected)) ||
		o.qty <= 0 || o.price <= 0 || int64(o.price)*int64(o.qty) > int64(math.MaxInt32-o.seller.count(57)) {
		return false
	}
	for _, l := range t.giranLots(o.seller, now) {
		if l.v.ObjectID != o.object || l.v.ItemID != o.item {
			continue
		}
		ref := t.g.defs[o.item].price
		if ref != l.v.def.price || o.price < giranFloor(ref) || o.price > t.giranCeiling(o.item, ref) {
			return false
		}
		qty, gain := t.giranBid(o.buyer, l, o.price, now)
		return qty == o.qty && gain > 0 && o.seller.fitsStock([2]offer{{id: 57, count: o.price * o.qty}})
	}
	return false
}
