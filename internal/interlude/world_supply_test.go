package interlude

import (
	"fmt"
	"l2solo/internal/storage"
	"testing"
)

func TestBotSpecializations(t *testing.T) {
	g := &Game{}
	g.classes = roster{}
	m := courseMap{extended: true}
	for parent, paths := range map[int32][]int32{4: {5, 6}, 11: {12, 13, 14}, 15: {16, 17}, 19: {20, 21}, 22: {23, 24}, 32: {33, 34}, 35: {36, 37}, 45: {46}, 56: {57}} {
		for _, id := range paths {
			g.classes[id] = template{class: id}
			if secondParent(id) != parent || starterFor(id) != starterFor(parent) {
				t.Fatal(parent, id)
			}
		}
		s := play{game: g, selected: &storage.InterludeCharacter{ClassID: parent}}
		seen := map[int32]bool{}
		for slot := 4; slot <= 78; slot++ {
			zone := 1 + (slot-4)%5
			if slot > 18 {
				zone = (slot - 19) % 6
			}
			if []int32{0, 10, 18, 31, 44, 53}[zone] != starterFor(parent) {
				continue
			}
			s.user = fmt.Sprintf("w1_starter_%d", slot)
			if s.alternate(starterFor(parent)) != (parent == 15 || parent == 22 || parent == 35) {
				continue
			}
			if s.specialization(&courseMap{}, parent) != paths[0] {
				t.Fatal("legacy view", parent)
			}
			seen[s.specialization(&m, parent)] = true
		}
		for _, id := range paths {
			if !seen[id] {
				t.Fatal("unreachable", parent, id)
			}
		}
	}
	s := play{game: g, user: "w1_starter_4", selected: &storage.InterludeCharacter{ClassID: 11}, bags: map[int32]bag{}}
	s.journal[230] = 1
	if s.specialization(&m, 11) != 14 {
		t.Fatal("accepted trial")
	}
	s.journal[230] = 0
	s.bags[0] = bag{{InterludeItem: storage.InterludeItem{ItemID: 3307, EquippedSlot: -1, Quantity: 1}}}
	if s.specialization(&m, 11) != 13 {
		t.Fatal("existing mark")
	}
}

func TestBotMarketLimits(t *testing.T) {
	for level, grade := range map[int32]string{39: "", 40: "C", 51: "C", 52: "B", 60: "B", 61: "A", 75: "A", 76: "S", 80: "S"} {
		if supplyGrade(level) != grade {
			t.Fatal(level)
		}
	}
	g := &Game{}
	g.classes = roster{12: {class: 12, maxLoad: 100}}
	g.defs = itemDefs{1867: {stackable: true, price: 10, weight: 1}}
	stock := func(id, n int32) held {
		return held{InterludeItem: storage.InterludeItem{ItemID: id, Quantity: n, EquippedSlot: -1}}
	}
	buyer := &play{game: g, selected: &storage.InterludeCharacter{ClassID: 12}, bags: map[int32]bag{0: {stock(57, 100)}}}
	seller := &play{game: g, selected: &storage.InterludeCharacter{ClassID: 57}, bags: map[int32]bag{0: {stock(1867, 3)}}}
	r := craftRecipe{Materials: []craftItem{{1867, 1}, {1867, 1}}}
	if deals, ok := buyer.quoteSupply(seller, r, 30); !ok || len(deals) != 1 || deals[0].cost != 20 {
		t.Fatal(deals, ok)
	}
	if _, ok := buyer.quoteSupply(seller, r, 31); ok {
		t.Fatal("budget")
	}
	seller.bags[0][0].Quantity = 2
	if _, ok := buyer.quoteSupply(seller, r, 30); ok {
		t.Fatal("last unit")
	}
	seller.bags[0][0].Quantity = 3
	for _, d := range []itemDef{{stackable: true, price: 10, category: 3}, {stackable: true, price: 10, petRestricted: true}, {stackable: true, price: 10, weight: 51}, {price: 10}} {
		g.defs[1867] = d
		if _, ok := buyer.quoteSupply(seller, r, 30); ok {
			t.Fatal("invalid offer")
		}
	}
}

func TestBazaarPricing(t *testing.T) {
	b := botBazaar{}
	rows := []listing{{11, 100}, {12, 100}}
	for range 20 {
		b.sold = map[int32]bool{}
		b.sale(11)
		b.sale(11)
		b.reprice(rows)
	}
	if b.rates[11] != 150 || b.rates[12] != 60 || rows[0].price != 100 {
		t.Fatal(b.rates, rows)
	}
	b.sold = map[int32]bool{}
	b.sale(12)
	b.reprice(rows)
	if b.rates[11] != 140 || b.rates[12] != 70 {
		t.Fatal("reverse demand", b.rates)
	}
}
