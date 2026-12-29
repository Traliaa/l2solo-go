// CT0 BuyList, SellList, RequestBuyItem and RequestSellItem.
package interlude

import (
	"context"
	"l2solo/internal/storage"
	"math"
)

type offer struct{ object, id, count, price, enchant int32 }

func (s *play) offers(n *npc) []offer {
	var out []offer
	if s.selling {
		for _, v := range s.bag() {
			if v.ObjectID != s.petControl && v.ItemID != 57 && v.EquippedSlot < 0 && !v.def.noSale && v.def.category != 3 && v.def.price >= 2 {
				out = append(out, offer{v.ObjectID, v.ItemID, v.Quantity, v.def.price / 2, v.EnchantLevel})
			}
		}
		return out
	}
	return s.game.buyOffers(n, s.shop)
}
func (g *Game) buyOffers(n *npc, list int32) []offer {
	var out []offer
	for _, v := range g.shops[list].Items {
		d, ok := g.defs[v.ID]
		if !ok || v.Count != nil && *v.Count >= 0 || v.ID == 57 || d.category == 3 || len(d.herb) != 0 {
			continue
		}
		price := d.price
		if v.Price != nil && *v.Price >= 0 {
			price = *v.Price
		}
		if price <= 0 || price < d.price/2 {
			continue
		}
		unit := float64(price) * (1 + float64(g.tax[n.id])/100)
		if unit > math.MaxInt32 {
			continue
		}
		out = append(out, offer{0, v.ID, 0, int32(unit), 0})
	}
	return out
}
func (s *play) shopMenu(n *npc, id int32, selling bool) error {
	s.npcMenu = npcMenu{merchant: n.id, shop: id, selling: selling}
	rows := s.offers(n)
	if len(rows) > 1900 {
		return s.send(packet{37})
	}
	msg := packet{0x11}.ints(s.count(57), id).short(uint16(len(rows)))
	if selling {
		msg[0] = 0x10
	}
	for _, v := range rows {
		d := s.game.defs[v.id]
		msg = msg.short(d.kind).ints(v.object, v.id, v.count).short(d.category).short(0).ints(d.mask).short(uint16(v.enchant)).zero(4).ints(v.price)
	}
	return s.send(msg, packet{37})
}
func (s *play) trade(b []byte) error {
	fail := func() error { return s.send(packet{37}) }
	n := s.serviceNPC()
	if n == nil || s.merchant != n.id {
		return fail()
	}
	canTrade := n.data.Type == "Merchant" || n.data.Type == "Fisherman" && s.anglingData() != nil
	if !canTrade || len(b) < 9 || s.selling != (b[0] == 0x1e) || int32(le.Uint32(b[1:])) != s.shop {
		return fail()
	}
	width := 8
	if s.selling {
		width = 12
	}
	size := int(le.Uint32(b[5:]))
	if size < 1 || size > 100 || len(b) != 9+width*size {
		return fail()
	}
	catalog := map[int32]offer{}
	for _, v := range s.offers(n) {
		key := v.id
		if s.selling {
			key = v.object
		}
		catalog[key] = v
	}
	slots := len(s.bag())
	var weight, total int64
	for _, v := range s.bag() {
		weight += int64(v.Quantity) * int64(v.def.weight)
	}
	var order []offer
	for off := 9; off < len(b); off += width {
		key := int32(le.Uint32(b[off:]))
		v, ok := catalog[key]
		delete(catalog, key)
		count := int32(le.Uint32(b[off+width-4:]))
		if !ok || count <= 0 || s.selling && (v.id != int32(le.Uint32(b[off+4:])) || count > v.count) {
			return fail()
		}
		if !s.selling {
			d := s.game.defs[v.id]
			if !d.stackable && count != 1 {
				return fail()
			}
			if !d.stackable || s.receivingStack(v.id) == nil {
				slots++
			}
			weight += int64(count) * int64(d.weight)
			if weight > int64(s.base().maxLoad) {
				return fail()
			}
		}
		total += int64(count) * int64(v.price)
		if total > math.MaxInt32 {
			return fail()
		}
		v.count = count
		order = append(order, v)
	}
	maxSlots := 80
	if dwarfCraftLimit(s.selected.ClassID) > 0 {
		maxSlots = 100
	}
	if !s.selling && (slots > maxSlots || total > int64(s.count(57))) {
		return fail()
	}
	selling := s.selling
	s.npcMenu = npcMenu{}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if !selling {
			if err := s.spend(ctx, q, s.findItem(57), int32(total)); err != nil {
				return err
			}
			for _, v := range order {
				if err := s.give(ctx, q, v.id, v.count); err != nil {
					return err
				}
			}
			return nil
		}
		for _, v := range order {
			var item *held
			for i, h := range s.bag() {
				if h.ObjectID == v.object {
					item = &s.bag()[i]
					break
				}
			}
			if err := s.spend(ctx, q, item, v.count); err != nil {
				return err
			}
		}
		return s.give(ctx, q, 57, int32(total))
	})
	return s.exchangeResult(err)
}
