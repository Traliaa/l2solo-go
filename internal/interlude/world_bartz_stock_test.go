package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func stockHunter(t *testing.T, money, stock int32) *play {
	t.Helper()
	defs := itemDefs{
		57:   {stackable: true},
		1060: {price: 10, weight: 1, stackable: true, potion: &potionEffect{Power: 2, Ticks: 3, Seconds: 15, Reuse: 10000}},
	}
	g := &Game{}
	g.server.ID = 1
	g.classes = roster{0: {level: 1, hp: 100, run: 115, maxLoad: 1000, mods: &statMods{}}}
	g.defs = defs
	s := &play{ctx: t.Context(), game: g, stream: &stream{Conn: &packetSink{}}, user: "w1_starter_4", inside: true, worldBot: true, writes: &pulseWrites{at: time.Now()}, bags: map[int32]bag{}}
	s.selected = &character{ObjectID: 1, OwnerName: s.user}
	s.enter()
	s.bags[1] = bag{{storage.InterludeItem{ItemID: 57, ObjectID: 2, Quantity: money, EquippedSlot: -1}, defs[57]}}
	if stock > 0 {
		s.bags[1] = append(s.bags[1], held{storage.InterludeItem{ItemID: 1060, ObjectID: 3, Quantity: stock, EquippedSlot: -1}, defs[1060]})
	}
	return s
}

func TestBartzStockOrder(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	if stockReserve(16) != 5000 || stockReserve(17) != 5100 || stockReserve(80) != 24000 {
		t.Fatal("level reserve")
	}
	for _, tc := range []struct{ money, stock, price, want int32 }{
		{5000, 0, 10, 0}, {5049, 0, 10, 0}, {5050, 0, 10, 5}, {5010, 4, 10, 1},
		{10000, 4, 10, 46}, {10000, 5, 10, 0}, {10000, 0, 10, 50}, {10000, 0, 100, 10},
		{10000, 0, 0, 0}, {10000, 0, -1, 0},
	} {
		s := stockHunter(t, tc.money, tc.stock)
		cart := s.stockCart([]offer{{id: 1060, price: tc.price}}, 1, false)
		if cart[0].count != tc.want {
			t.Errorf("%+v: %v", tc, cart)
		}
	}
}

func TestBartzStockMerchant(t *testing.T) {
	s := stockHunter(t, 10000, 0)
	n := &npc{id: 7, data: &npcData{ID: 30101, Type: "Merchant"}, point: point{x: 1000}}
	s.game.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 1060}}}}
	s.game.tax = map[int32]int32{7: 10}
	m := &courseMap{stores: []townStore{{n, 89}}}
	t.Setenv("L2SOLO_BARTZ_STOCK", "0")
	if a := s.townSupplies(m).restock; a == nil || a.cart[0].count != 1 {
		t.Fatal("default changed")
	}
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	step := s.townSupplies(m)
	if a := step.restock; a == nil || a.cart[0].count != 50 || a.cart[0].price != 11 || a.vendor != n {
		t.Fatal("missing taxed stock plan", a)
	}
	s.merchant, s.shop = n.id, 89
	// No purchase is possible without an active server-side interaction.
	if err := s.buyStock(n, step); err != nil || s.count(57) != 10000 || s.count(1060) != 0 {
		t.Fatal("remote purchase", err)
	}
	s.game.classes[0] = template{maxLoad: 49, mods: &statMods{}, run: 115}
	if s.townSupplies(m).restock != nil {
		t.Fatal("overweight trip")
	}
	s.game.classes[0] = template{maxLoad: 1000, mods: &statMods{}, run: 115}
	s.game.defs[1060] = itemDef{price: 10, stackable: true}
	if s.townSupplies(m).restock != nil {
		t.Fatal("unresolved potion")
	}
}

func TestBartzStockCombinedBudget(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	s := stockHunter(t, 5540, 0)
	s.game.defs[6702] = itemDef{grade: "B", handler: "SoulShots", shotSkill: 2039, shotLevel: 1, stackable: true}
	s.bags[1] = append(s.bags[1], held{storage.InterludeItem{ItemID: 6701, Quantity: 1, EquippedSlot: 7}, itemDef{grade: "B", ss: 2}})
	cart := s.stockCart([]offer{{id: 6702, price: 2}, {id: 1060, price: 10}}, 1, true)
	if cart[0].count != 50 || cart[1].count != 20 {
		t.Fatal("reserve and charge cost", cart)
	}
}

func TestBartzStockConsumption(t *testing.T) {
	for _, tc := range []struct {
		flag    string
		hp      float64
		pending int
	}{
		{"0", 24, 1}, {"0", 25, 0}, {"1", 0, 0}, {"1", 69, 1}, {"1", 70, 0}, {"1", 71, 0},
	} {
		t.Setenv("L2SOLO_BARTZ_STOCK", tc.flag)
		s := stockHunter(t, 0, 1)
		s.health = tc.hp
		if err := s.emergencyPotion(s.writes.at, 100); err != nil || len(s.writes.potions) != tc.pending {
			t.Fatalf("%+v: %v, queued %d", tc, err, len(s.writes.potions))
		}
		if tc.pending == 1 && s.writes.potions[0].item != s.findItem(1060) {
			t.Fatal("wrong inventory object")
		}
	}
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	for _, block := range []func(*play){
		func(s *play) { s.potion.ready = s.writes.at.Add(time.Second) },
		func(s *play) { s.potion.next = s.writes.at.Add(time.Second) },
		func(s *play) { s.startReuse(2031, 1, s.writes.at, 1000) },
		func(s *play) { s.store = &privateStore{} },
		func(s *play) { s.selected.OwnerName = "other" },
		func(s *play) { s.worldBot = false },
		func(s *play) { s.bags[1] = s.bags[1][:1] },
	} {
		s := stockHunter(t, 0, 1)
		s.health = 50
		block(s)
		if err := s.emergencyPotion(s.writes.at, 100); err != nil || len(s.writes.potions) != 0 {
			t.Fatalf("invalid use %v", err)
		}
	}
}
