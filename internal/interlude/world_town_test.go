package interlude

import (
	"os"
	"testing"
	"time"
)

// Called only by the disposable career fixture, after regular level 52 re-entry.
func testSupplyReturn(t *testing.T, w *worldTrio, field point, spawn func(int32, int32, point) *npc) {
	// This fixture verifies the original low-budget travel and purchase policy.
	t.Setenv("L2SOLO_BARTZ_SHOTS", "0")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g := w.g
	g.npcs = cells{}
	g.mobiles = nil
	town := field
	town.x += 4400
	vendor := spawn(30101, 0, town)
	vendor.data.Type = "Merchant"
	vendor.data.pages[0] = "<html><a action=\"bypass -h npc_%objectId%_Buy 89\">Buy</a></html>"
	g.tax = map[int32]int32{vendor.id: 10}
	g.defs[6701] = itemDef{slot: 7, grade: "B", ss: 2, sps: 1, weaponType: "SWORD", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 450, "pAtkRange": 60}}
	g.defs[6702] = itemDef{slot: -1, grade: "B", price: 2, handler: "SoulShots", shotSkill: 2039, shotLevel: 1, stackable: true}
	g.defs[6703] = itemDef{slot: -1, grade: "D", price: 1, handler: "SoulShots", shotSkill: 2039, shotLevel: 1, stackable: true}
	g.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 1060}, {ID: 6702}, {ID: 6703}}}}
	_, err := g.db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$1,pos_y=$2,pos_z=$3 WHERE object_id=(SELECT actor FROM world_one_starters WHERE slot=4)", field.x, field.y, field.z)
	must(err)
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) SELECT actor,6701,1,7 FROM world_one_starters WHERE slot=4")
	must(err)
	mob := spawn(20322, 52, field)
	mob.data.Reward.XP = 25
	mob.hp, mob.maxHP = 200, 200
	must(w.refresh(ctx))
	s := w.members[3]
	var p *huntingParty
	for _, party := range w.parties {
		if party.members[0] == s {
			p = party
		}
	}
	if p == nil {
		t.Fatal("missing hunter")
	}
	// A price change must invalidate the planned list, and a poor
	// character must keep hunting instead of travelling for a partial charge.
	plan := s.townSupplies(&w.campus)
	if plan.restock == nil {
		t.Fatal("missing plan")
	}
	g.tax[vendor.id] = 60
	if fresh := s.townSupplies(&w.campus); fresh.restock == nil || fresh.restock.cart == plan.restock.cart {
		t.Fatal("stale tax")
	}
	g.tax[vendor.id] = 10
	money := s.findItem(57)
	balance := money.Quantity
	money.Quantity = 39
	if s.townSupplies(&w.campus).restock != nil {
		t.Fatal("unaffordable trip")
	}
	money.Quantity = balance
	g.defs[6704] = itemDef{slot: -1, grade: "B", handler: "SpiritShot", shotSkill: 2061, shotLevel: 1, stackable: true}
	g.defs[6705] = itemDef{slot: -1, grade: "B", handler: "BlessedSpiritShot", shotSkill: 2062, shotLevel: 1, stackable: true}
	for _, id := range []int32{6704, 6705} {
		cart := s.stockCart([]offer{{id: 6702, price: 1}, {id: id, price: 3}}, 2, true)
		if cart[1].id != id || cart[1].count != 20 {
			t.Fatal("magic charges", cart)
		}
	}
	must(s.syncNPCs())
	mob.provoke(s.actor)
	if !p.underAttack() {
		t.Fatal("departure under attack")
	}
	mob.hate = nil
	mob.damage = nil
	start := s.selected.Xp
	now := time.Now()
	visited, returned := false, false
	restart := os.Getenv("TEST_TRIO_RESTART") == "1"
	resets := 0
	for tick := range 400 {
		now = now.Add(500 * time.Millisecond)
		before := position(s.selected)
		must(p.pulse(now))
		if delta := distance3(before, position(s.selected)); delta > float64(s.speed())*.5+3 {
			t.Fatal("supply movement exceeded one tick", tick, delta)
		}
		if s.count(1060) == 1 && !visited {
			if distance3(position(s.selected), town) > 220 || s.count(57) != 705 || s.count(6702) != 32 || s.count(6703) != 0 {
				t.Fatal("purchase", s.count(57), s.count(6702), position(s.selected))
			}
			visited = true
			t.Log("town purchase", tick, s.count(57), s.count(6702))
		}
		if restart && (resets == 0 && !visited && distance3(field, position(s.selected)) > 1100 || resets == 1 && visited || resets == 2 && distance3(town, position(s.selected)) > 1100) {
			cash, shots := s.count(57), s.count(6702)
			must(w.close())
			must(w.refresh(ctx))
			s = w.members[3]
			if s.errand == nil || s.errand.HeadingBack != visited || s.count(57) != cash || s.count(6702) != shots {
				t.Fatal("restart", resets, s.errand, cash, shots)
			}
			p = nil
			for _, party := range w.parties {
				if party.members[0] == s {
					p = party
				}
			}
			if p == nil {
				t.Fatal("missing party")
			}
			resets++
			t.Log("recovered", resets, position(s.selected), cash, shots)
			continue
		}
		if visited && p.trip == nil && distance3(position(s.selected), field) < 240 {
			returned = true
		}
		if s.selected.Xp > start {
			if !returned || s.count(6702) >= 32 || s.count(57) != 705 {
				t.Fatal("premature hunt", tick, visited, returned, s.count(57), s.count(6702))
			}
			t.Log("resumed hunt", tick, s.selected.Xp-start, s.count(6702))
			break
		}
	}
	if restart {
		var pending int
		must(g.db.QueryRowContext(ctx, "SELECT count(*) FROM bot_errands").Scan(&pending))
		if resets != 3 || pending != 0 {
			t.Fatal("incomplete recovery", resets, pending)
		}
	}
	if !returned || s.selected.Xp <= start {
		var dbxp int64
		must(g.db.QueryRowContext(ctx, "SELECT xp FROM interlude_characters WHERE object_id=$1", s.selected.ObjectID).Scan(&dbxp))
		t.Log("xp", start, s.selected.Xp, dbxp, "mob", mob.hp, mob.damage[s.actor], "presence", s.actor.here.Load(), s.health, s.auto != nil, s.target, p.focus == mob, s.ready.Sub(now))
		t.Fatal("trip stalled", position(s.selected), visited, returned, p.trip != nil, s.count(57), s.count(6702), s.huntShotKind())
	}
	charges, xp := s.count(6702), s.selected.Xp
	must(w.close())
	must(w.refresh(ctx))
	s = w.members[3]
	if s.count(6702) != charges || s.count(57) != 705 || s.count(1060) != 1 || s.selected.Xp != xp || s.townSupplies(&w.campus).restock != nil {
		t.Fatal("restock after re-entry")
	}
	t.Log("town inventory and XP persisted")
	testMageRoutes(t, w, field, spawn)
}
