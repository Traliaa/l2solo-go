package interlude

import (
	"l2solo/internal/storage"
	"testing"
)

// CT0 3008100, a 10% tax and an equipped no-grade weapon that consumes
// two soulshots per hit. The weapon's charge count is a fixture.
func qaMixedCart(t *testing.T, path qaPath, room int32) (*play, *npc) {
	t.Helper()
	s := qaSupplyHunter(t, path, room)
	g := s.game
	g.defs[7000] = s.bag()[1].def
	g.defs[7001] = itemDef{slot: 7, ss: 2}
	g.defs[1835] = itemDef{handler: "SoulShots", shotSkill: 2039, shotLevel: 1, stackable: true, price: 7, weight: 4}
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 7001, ObjectID: 4, EquippedSlot: 7, Quantity: 1}, g.defs[7001]})
	n := &npc{id: 74, data: &npcData{Type: "Merchant", ID: 30081}, point: position(s.selected)}
	g.shops = map[int32]storeList{3008100: {NPCs: []int32{30081}, Items: []product{{ID: 1835}, {ID: 1060}}}}
	g.tax = map[int32]int32{n.id: 10}
	s.visible = map[int32]*npc{n.id: n}
	s.target, s.merchant, s.shop = n.id, n.id, 3008100
	return s, n
}

func TestQACartMixed(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	for _, flag := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_SHOTS", flag)
		for _, path := range qaPaths {
			for _, tc := range []struct{ free, potions, shots int32 }{
				{7, 0, 0}, {8, 0, 2}, {24, 0, 6}, {25, 5, 0}, {245, 49, 0}, {257, 50, 0}, {258, 50, 2}, {273, 50, 4}, {274, 50, 6}, {350, 50, 6},
			} {
				s, n := qaMixedCart(t, path, tc.free)
				k := s.huntShotKind()
				cart := s.stockCart(s.offers(n), k, s.needsCharges(k))
				if cart[0].count != tc.potions || cart[1].count != tc.shots || cart[0].price*cart[0].count+cart[1].price*cart[1].count != 99*tc.potions+7*tc.shots || !s.fitsStock(cart) {
					t.Fatalf("shots=%s class=%d free=%d cart=%v", flag, path.second, tc.free, cart)
				}
			}
		}
	}
}

func TestQACartPouchMinimum(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
	for _, tc := range []struct{ room, want int32 }{{39 * 4, 0}, {40 * 4, 40}} {
		s, n := qaMixedCart(t, qaPaths[0], tc.room)
		s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 1835, ObjectID: 5, Quantity: 280, EquippedSlot: -1}, s.game.defs[1835]})
		tmpl := s.game.classes[s.selected.ClassID]
		tmpl.maxLoad = s.base().maxLoad + 280*4
		s.game.classes[s.selected.ClassID] = tmpl
		cart := s.budgetCart(s.offers(n)[:1], 1, true, 5000)
		if cart[1].count != tc.want {
			t.Fatal(tc, cart)
		}
	}
}
