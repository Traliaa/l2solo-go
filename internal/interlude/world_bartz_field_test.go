package interlude

import (
	"os"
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
	weapon := bartzTestWeapon("BLUNT", 90)
	cash, shots := int32(10000), int32(0)
	kit := os.Getenv("L2SOLO_BARTZ_KIT") == "1"
	if kit {
		cash = 50000
		knight := g.classes[4]
		knight.maxLoad = 10000
		g.classes[4] = knight
	}
	items := []product{{ID: 1060}}
	if os.Getenv("L2SOLO_BARTZ_SHOTS") == "1" {
		weapon.ss = 2
		g.defs[1835] = itemDef{slot: -1, price: 10, stackable: true, handler: "SoulShots", shotSkill: 2039, shotLevel: 1}
		items = append(items, product{ID: 1835})
		// 10% of 50000, less 50 potions at 11 each, rounded down to pairs.
		cash, shots = 50000, 404
	}
	g.defs[6101] = weapon
	g.defs[6102] = bartzTestWeapon("DAGGER", 150)
	_, err := g.db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id IN (57,1060,6101,6102)", id)
	must(err)
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,$2),($1,6101,1),($1,6102,1)", id, cash)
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
	g.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: items}}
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
	left := cash - (50+shots)*11
	if s.count(57) != left || s.count(1060) != 50 || s.count(1835) != shots {
		t.Fatal("taxed order", s.count(57), s.count(1060), s.count(1835))
	}
	s.health = s.base().hp / 2
	must(s.emergencyPotion(time.Now(), s.base().hp))
	if s.potion.next.IsZero() || s.count(1060) != 49 {
		t.Fatal("missing dose", s.count(1060))
	}
	must(w.close())
	must(w.refresh(ctx))
	s = w.members[0]
	if s.selected.ObjectID != id || s.count(57) != left || s.count(1060) != 49 || s.dutyHand() != 6101 || s.count(1835) != shots {
		t.Fatal("lost inventory on re-entry", s.count(57), s.count(1060), s.dutyHand())
	}
	t.Log("taxed order after re-entry", s.count(1835), "shots,", s.count(57), "adena")
	if !kit {
		return
	}
	// A second visit offers an affordable cuirass and a stronger piece above
	// the knight's grade. Exercise the real buy bypass and UseItem packet.
	armor := itemDef{slot: 10, mask: 1024, kind: 1, heavy: true, grade: "NONE", price: 2000, stats: map[string]int32{"pDef": 80}}
	g.defs[6103] = armor
	armor.grade, armor.stats = "S", map[string]int32{"pDef": 300}
	g.defs[6104] = armor
	n.data.pages = map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 89">Buy</a>`}
	g.shops[89] = storeList{NPCs: []int32{30101}, Items: []product{{ID: 6104}, {ID: 6103}}}
	var market courseMap
	market.index(g)
	must(s.syncNPCs())
	now := time.Now()
	order := s.supplyStep(&market, now)
	if order.buy.id != 6103 || order.buy.price != 2200 || order.list != 89 || order.npc != n.data.ID {
		t.Fatal("expected taxed armor order", order.buy, order.list, order.npc, market.vendors, s.kitBudget(), s.base().maxLoad, s.gearUpgrade(), s.candidateScore()(6103))
	}
	order.commands = []string{"npc_960001_Buy 89"}
	must(s.visitCourse(n, order, now))
	pick = s.gearUpgrade()
	if chest := s.findItem(6103); chest == nil || pick == 0 || chest.ObjectID != pick {
		t.Fatal("missing armor upgrade", pick, s.count(6103), s.count(57))
	}
	must(s.process(ctx, packet{0x14}.ints(pick, 0)))
	must(s.visitCourse(n, order, now.Add(time.Second)))
	must(w.close())
	must(w.refresh(ctx))
	s = w.members[0]
	var pieces, worn int
	must(g.db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE item_id=6103 AND equipped_slot=10)
 FROM interlude_items WHERE character_id=$1 AND item_id IN (6103,6104)`, id).Scan(&pieces, &worn))
	if pieces != 1 || worn != 1 || s.count(57) != left-2200 {
		t.Fatal("armor settlement", pieces, worn, s.count(57))
	}
	t.Log("one equipped cuirass after repeated visit and re-entry,", s.count(57), "adena")
}
