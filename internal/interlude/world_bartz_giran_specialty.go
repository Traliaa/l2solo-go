package interlude

import (
	"hash/fnv"
	"maps"
	"math"
	"os"
	"time"
)

type giranSupplyMarket struct {
	turn int
	next time.Time
}

func (t *worldTrio) specialtyEnabled() bool {
	return t.giranDemandEnabled() && os.Getenv("L2SOLO_BARTZ_SPECIALTY") == "1"
}

// Give the first supply survey a chance before a free smith sits down
// at a workshop. Orders for existing stores continue to be processed.
func (t *worldTrio) specialtyLoading() bool {
	h := &t.peerTrade.history
	return h.loading != nil && h.prices == nil && t.specialtyEnabled()
}

// Stable across respawns, account slots and process restarts. A modest
// preference lets a severe shortage outrank the usual line of goods.
func giranSpecialty(user string) giranKind {
	h := fnv.New32a()
	_, _ = h.Write([]byte(user))
	return []giranKind{giranEquipment, giranPotion, giranSoul, giranSpirit}[h.Sum32()%4]
}

func giranSmith(s *play) bool {
	switch s.selected.ClassID {
	case 56, 57, 118:
		return s.craftRank() > 0 && len(s.botBook) > 0
	}
	return false
}

// GiranCraft.needs. Only fund the final missing material of one learned
// recipe. A duplicate ingredient row counts towards the same batch.
func (t *worldTrio) giranShortage(b *play, r craftRecipe) (int32, int32) {
	if r.ID <= 0 || r.Kind != "dwarven" || r.Level < 1 || r.Level > b.craftRank() || r.Cost.MP <= 0 || r.Cost.MP > b.mp ||
		r.Chance <= 0 || r.Chance > 100 || r.Output.ID <= 0 || r.Output.Count <= 0 || b.count(r.Output.ID) > 0 {
		return 0, 0
	}
	out := t.g.defs[r.Output.ID]
	if out.category == 3 || out.price <= 0 || out.temporary {
		return 0, 0
	}
	required := map[int32]int64{}
	for _, v := range r.Materials {
		if v.Count <= 0 || v.ID <= 0 {
			return 0, 0
		}
		required[v.ID] += int64(v.Count)
	}
	for _, h := range b.bag() {
		if h.EquippedSlot < 0 && h.CharacterID == b.actor.id && h.Quantity > 0 && required[h.ItemID] > 0 {
			required[h.ItemID] -= int64(h.Quantity)
		}
	}
	var item, qty int32
	for id, n := range required {
		if n <= 0 {
			continue
		}
		// MarketEconomy.inspect's basket of basic CT0 materials. Never
		// source scrolls, trial objects or consumables as ingredients.
		if item != 0 || n > 30 || id < 1864 || id > 1873 || id == r.Output.ID || id == r.Scroll || !t.campus.ingredients[id] {
			return 0, 0
		}
		item, qty = id, int32(n)
	}
	return item, qty
}

func (t *worldTrio) giranMaterialPrice(b *play, id, qty int32) int32 {
	d := t.g.defs[id]
	if qty <= 0 || qty > 30 || d.price <= 0 || d.price > 50000 || d.weight < 0 || !d.stackable || d.slot >= 0 || d.category == 3 ||
		d.temporary || d.noDrop || d.noDestroy || d.noSale || d.noTrade || d.petRestricted || d.petSpecies != "" ||
		d.arrow || d.lure || d.potion != nil || len(d.herb) > 0 || d.shot() != 0 {
		return 0
	}
	price := min(t.peerTrade.history.prices[id], t.giranCeiling(id, d.price))
	if price < giranFloor(d.price) || price*qty > min(b.kitBudget(), (b.count(57)-5000)/3) {
		return 0
	}
	slots, weight := b.kitRoom()
	if (slots <= 0 && b.receivingStack(id) == nil) || int64(qty)*int64(d.weight) >= weight || !b.fitsStock([2]offer{{id: id, count: qty}}) {
		return 0
	}
	return price
}

// Preserve a working stock for the seller. A crafter's own materials
// never enter the supply pool, including recently acquired lots.
func (t *worldTrio) giranSupplier(s *play, id, qty, price int32, now time.Time) int32 {
	if s.craftRank() > 0 || len(s.botBook) > 0 || now.Before(t.peerTrade.bought[[2]int32{s.actor.id, id}]) {
		return 0
	}
	h := s.findItem(id)
	if h == nil || h.CharacterID != s.actor.id || h.EnchantLevel != 0 || h.Quantity-10 < qty || h.ObjectID <= 0 ||
		s.marketItem(h.ObjectID, qty, 0) == nil || s.count(57) > math.MaxInt32-qty*price || !s.fitsStock([2]offer{{id: 57, count: qty * price}}) {
		return 0
	}
	return h.ObjectID
}

func (t *worldTrio) giranSupplyOffer(now time.Time) peerOffer {
	m := &t.peerTrade.specialty
	var smiths, sellers []*play
	for range min(len(t.parties), 80) {
		p := t.parties[m.turn%len(t.parties)]
		m.turn = (m.turn + 1) % len(t.parties)
		if len(p.members) != 1 || t.giranTravelBusy(p) {
			continue
		}
		s := p.members[0]
		if !t.peerFree(s, now) || !giranSolo(p, s, now) || !giranCenter(position(s.selected)) || s.sitting {
			continue
		}
		if giranSmith(s) {
			smiths = append(smiths, s)
		} else {
			sellers = append(sellers, s)
		}
	}
	if len(smiths) == 0 || len(sellers) == 0 {
		return peerOffer{}
	}
	var best peerOffer
	checked := 0
	for _, b := range smiths {
		for _, recipe := range b.botBook {
			checked++
			if checked > 240 {
				return best
			}
			r := t.g.recipes[recipe]
			if r.ID != recipe {
				continue
			}
			id, qty := t.giranShortage(b, r)
			if qty == 0 || now.Before(t.peerTrade.bought[[2]int32{b.actor.id, id}]) {
				continue
			}
			strength := t.peerTrade.history.demand[id].pressure(giranFlow{})
			if strength <= 0 {
				continue
			}
			price := t.giranMaterialPrice(b, id, qty)
			if price == 0 {
				continue
			}
			gain := int64(strength) * int64(qty)
			if gain <= best.gain {
				continue
			}
			for _, s := range sellers {
				if !peerNear(s, b) {
					continue
				}
				obj := t.giranSupplier(s, id, qty, price, now)
				if obj == 0 {
					continue
				}
				best = peerOffer{seller: s, buyer: b, item: id, object: obj, qty: qty, price: price, gain: gain, giran: true, recipe: recipe}
				break
			}
		}
	}
	return best
}

func (t *worldTrio) giranSupplyPulse(now time.Time) {
	m := &t.peerTrade
	if !t.specialtyEnabled() || !t.g.report.Warsmith || m.pending != nil || now.Before(m.next) ||
		now.Before(m.specialty.next) || len(m.history.demand) == 0 {
		return
	}
	m.specialty.next = now.Add(15 * time.Second)
	maps.DeleteFunc(m.bought, func(_ [2]int32, until time.Time) bool { return !now.Before(until) })
	o := t.giranSupplyOffer(now)
	if o.buyer != nil {
		if !t.giranProductionEnabled() {
			o.recipe = 0
		}
		t.dispatchPeer(o, nil)
	}
}
