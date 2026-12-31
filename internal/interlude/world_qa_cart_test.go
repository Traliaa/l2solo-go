package interlude

import (
	"testing"

	"l2solo/internal/storage"
)

// The Giran and Oren grocery lists carry CT0 item 1060. At a 10%
// shop tax its reference price of 90 becomes 99 adena per potion.
func qaSupplyHunter(t *testing.T, path qaPath, room int32) *play {
	t.Helper()
	s := qaMidHunter(t, path)
	s.selected.ClassID, s.selected.Xp = path.second, 4000
	s.health = 100
	s.findItem(57).Quantity = 50000
	d := s.game.defs[1060]
	d.price, d.weight = 90, 5
	s.game.defs[1060] = d
	weight := s.base().maxLoad - room
	if weight < 0 {
		t.Fatal("load fixture", weight)
	}
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 7000, ObjectID: 3, EquippedSlot: -1, Quantity: 1}, itemDef{weight: weight}})
	return s
}

func TestQACartPotionRoom(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	t.Setenv("L2SOLO_BARTZ_SHOTS", "0")
	items := []offer{{id: 1060, price: 99}}
	for _, path := range qaPaths {
		for _, tc := range []struct{ free, want int32 }{{24, 0}, {25, 5}, {245, 49}, {250, 50}} {
			s := qaSupplyHunter(t, path, tc.free)
			cart := s.stockCart(items, 1, false)
			if cart[0].count != tc.want || !s.fitsStock(cart) || s.count(57) != 50000 {
				t.Errorf("class %d free %d got %v", path.second, tc.free, cart)
			}
			s.qaPilot = false
			if tc.free < 250 && s.stockCart(items, 1, false) != ([2]offer{}) {
				t.Fatal("ordinary stock changed")
			}
		}
		s := qaSupplyHunter(t, path, 245)
		limit := 80
		if path.second == 57 {
			limit = 100
		}
		for len(s.bag()) < limit {
			s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 7001, ObjectID: int32(100 + len(s.bag())), EquippedSlot: -1, Quantity: 1}, itemDef{}})
		}
		if s.stockCart(items, 1, false) != ([2]offer{}) {
			t.Fatal("no slot", path.second)
		}
		s.bag()[limit-1] = held{storage.InterludeItem{ItemID: 1060, ObjectID: 4, EquippedSlot: -1, Quantity: 4}, s.game.defs[1060]}
		if v := s.stockCart(items, 1, false)[0]; v.count != 45 {
			t.Errorf("class %d existing stack %v", path.second, v)
		}
		s.findItem(1060).Quantity = 5
		if s.stockCart(items, 1, false) != ([2]offer{}) {
			t.Fatal("already stocked")
		}
	}
}
