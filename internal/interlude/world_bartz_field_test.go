package interlude

import (
	"testing"
	"time"
)

// Run after the disposable trio's first transfers. Keep storage, shop,
// inventory and UseItem on their ordinary server paths.
func testBartzField(t *testing.T, w *worldTrio) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	t.Setenv("L2SOLO_BARTZ_GEAR", "1")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g := w.g
	id := w.members[0].selected.ObjectID
	must(w.close())
	defer func() { must(w.close()) }()
	g.defs[57] = itemDef{slot: -1, stackable: true}
	g.defs[1060] = itemDef{slot: -1, price: 10, stackable: true, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}
	g.defs[6101] = bartzTestWeapon("BLUNT", 90)
	g.defs[6102] = bartzTestWeapon("DAGGER", 150)
	_, err := g.db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id IN (57,1060,6101,6102)", id)
	must(err)
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,10000),($1,6101,1),($1,6102,1)", id)
	must(err)
	must(w.refresh(ctx))
	s := w.members[0]
	if s.selected.ObjectID != id || s.selected.ClassID != 4 {
		t.Fatal("expected the promoted knight")
	}
	pick := s.gearUpgrade()
	if weapon := s.findItem(6101); weapon == nil || pick == 0 || pick != weapon.ObjectID {
		t.Fatal("expected knight weapon", pick)
	}
	must(s.process(ctx, packet{0x14}.ints(pick, 0)))
	n := &npc{id: 960001, point: position(s.selected), data: &npcData{ID: 30101, Type: "Merchant"}, hp: 1, maxHP: 1}
	g.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 1060}}}}
	g.tax = map[int32]int32{n.id: 10}
	g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
	must(s.syncNPCs())
	if s.visible[n.id] != n {
		t.Fatal("vendor out of sight")
	}
	s.target = n.id
	must(s.shopMenu(n, 89, false))
	step := s.townSupplies(&courseMap{stores: []townStore{{n, 89}}})
	if step.restock == nil || step.restock.cart[0].count != 50 {
		t.Fatal("missing potion order", step.restock)
	}
	must(s.buyStock(n, step))
	if s.count(57) != 9450 || s.count(1060) != 50 {
		t.Fatal("taxed order", s.count(57), s.count(1060))
	}
	s.health = s.base().hp / 2
	must(s.emergencyPotion(time.Now(), s.base().hp))
	if s.potion.next.IsZero() || s.count(1060) != 49 {
		t.Fatal("missing dose", s.count(1060))
	}
	must(w.close())
	must(w.refresh(ctx))
	s = w.members[0]
	if s.selected.ObjectID != id || s.count(57) != 9450 || s.count(1060) != 49 || s.dutyHand() != 6101 {
		t.Fatal("lost inventory on re-entry", s.count(57), s.count(1060), s.dutyHand())
	}
}
