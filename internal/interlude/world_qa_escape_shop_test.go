package interlude

import (
	"fmt"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQAEscapeScrollShop(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	now := time.Now()
	_, s, _ := qaHolyHunter(t)
	g := s.game
	scroll := itemDef{price: 400, weight: 120, slot: -1, stackable: true, handler: "ItemSkills", etcType: "SCROLL", shotSkill: 2013, shotLevel: 1}
	g.defs[736] = scroll
	g.shops = map[int32]storeList{}
	g.tax = map[int32]int32{}
	m := &courseMap{qaEquipment: true}
	add := func(id, npcID, tax, offset int32) *npc {
		list := npcID * 100
		page := fmt.Sprintf(`<a action="bypass -h npc_%%objectId%%_Buy %d">`, list)
		n := &npc{id: id, point: position(s.selected), data: &npcData{Type: "Merchant", ID: npcID, pages: map[int]string{0: page}}}
		n.x += offset
		g.shops[list] = storeList{NPCs: []int32{npcID}, Items: []product{{ID: 1060}, {ID: 736}}}
		g.tax[id] = tax
		m.indexVendor(g, n)
		return n
	}
	oren := add(74, 30180, 15, 50)
	giran := add(73, 30081, 10, 100)
	reserve := stockReserve(40)
	s.findItem(57).Quantity = reserve + 439
	if s.qaScrollTrip(m, now).restock != nil {
		t.Fatal("spent the reserve")
	}
	s.findItem(57).Quantity++
	step := s.qaScrollTrip(m, now)
	if step.restock == nil || step.restock.vendor != giran || step.list != 3008100 || step.npc != 30081 ||
		step.buy != (offer{id: 736, price: 440, count: 1}) || step.restock.cart != [2]offer{step.buy} {
		t.Fatal("missing single taxed scroll", step.buy)
	}
	s.shop, s.merchant = step.list, giran.id
	s.visible = map[int32]*npc{giran.id: giran}
	check := func(want bool) {
		t.Helper()
		if s.qaScrollOrder(giran, step, now) != want {
			t.Fatalf("want order=%t", want)
		}
	}
	check(true)
	step.restock.back.fare = 1
	check(false)
	s.findItem(57).Quantity++
	check(true)
	s.journal[212] = 1
	check(false)
	s.journal[212] = 0
	g.tax[giran.id]++
	check(false)
	g.tax[giran.id]--
	s.selling = true
	check(false)
	s.selling = false
	step.restock.cart[0].count++
	check(false)
	step.restock.cart[0].count--
	delete(s.visible, giran.id)
	check(false)
	s.visible[giran.id] = giran
	s.findItem(57).Quantity = reserve + 500
	if q := s.qaScrollTrip(m, now); q.restock == nil || q.restock.vendor != giran {
		t.Fatal("preferred the closer but more expensive list")
	}
	limited := int32(1)
	g.shops[step.list].Items[1].Count = &limited
	check(false)
	if q := s.qaScrollTrip(m, now); q.restock == nil || q.restock.vendor != oren || q.list != 3018000 {
		t.Fatal("missing Oren fallback")
	}
	g.shops[step.list].Items[1].Count = nil
	bad := scroll
	bad.stackable = false
	g.defs[736] = bad
	check(false)
	bad = scroll
	bad.shotSkill = 2214
	g.defs[736] = bad
	check(false)
	g.defs[736] = scroll
	oren.x += 12000
	page := giran.data.pages[0]
	giran.data.pages[0] = ""
	check(false)
	if s.qaScrollTrip(m, now).restock != nil {
		t.Fatal("unadvertised or distant shop")
	}
	giran.data.pages[0] = page
	tpl := g.classes[5]
	tpl.maxLoad = 119
	g.classes[5] = tpl
	check(false)
	if s.qaScrollTrip(m, now).restock != nil {
		t.Fatal("overweight order")
	}
	tpl.maxLoad = 120
	g.classes[5] = tpl
	check(true)
	s.bags[1] = append(s.bag(), make(bag, 79)...)
	check(false)
	s.bags[1] = s.bag()[:1]
	check(true)
	if s.count(57) != reserve+500 || s.count(736) != 0 {
		t.Fatal("planning changed the inventory")
	}
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 736, ObjectID: 3, Quantity: 1, EquippedSlot: -1}, scroll})
	check(false)
	if s.qaScrollTrip(m, now).restock != nil {
		t.Fatal("duplicate scroll")
	}
}
