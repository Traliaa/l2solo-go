package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestWorldPartyLootFilter(t *testing.T) {
	m := courseMap{drops: map[int32][]int32{6801: {20322}}, ingredients: map[int32]bool{}}
	worn := map[int32]held{6: {InterludeItem: storage.InterludeItem{ItemID: 6103}, def: itemDef{slot: 6, grade: "B"}}}
	item := held{InterludeItem: storage.InterludeItem{ItemID: 6801, ObjectID: 22, EquippedSlot: -1, Quantity: 1}, def: discardHelmet()}
	if !m.disposable(item, worn) {
		t.Fatal("expected spare")
	}
	for name, change := range map[string]func(*held){
		"unknown":   func(v *held) { v.ItemID++ },
		"quest":     func(v *held) { v.def.category = 3 },
		"worn":      func(v *held) { v.EquippedSlot = 6 },
		"enchanted": func(v *held) { v.EnchantLevel = 1 },
		"recipe":    func(v *held) { v.def.etcType = "RECIPE" },
		"shot":      func(v *held) { v.def.handler = "SoulShots" },
		"potion":    func(v *held) { v.def.potion = &potionEffect{} },
		"resource":  func(v *held) { v.def.stackable = true },
		"protected": func(v *held) { v.def.noSale = true },
		"future":    func(v *held) { v.def.grade = "A" },
	} {
		h := item
		change(&h)
		if m.disposable(h, worn) {
			t.Fatal("sold", name)
		}
	}
	m.ingredients[item.ItemID] = true
	if m.disposable(item, worn) {
		t.Fatal("craft reserve")
	}
}
func discardHelmet() itemDef {
	return itemDef{slot: 6, kind: 1, category: 1, price: 101, grade: "D", stats: map[string]int32{"pDef": 9}, weight: 810}
}

func TestWorldPartyUnloadPressure(t *testing.T) {
	s, _ := shieldPair(t, shieldSkill(1040), 32)
	cls := s.game.classes[0]
	cls.maxLoad = 1000
	s.game.classes[0] = cls
	s.bags = map[int32]bag{s.selected.ObjectID: make(bag, 74)}
	b := s.bag()
	if s.inventoryPressure() {
		t.Fatal("too early")
	}
	b[0].Quantity = 1
	b[0].def.weight = 800
	if !s.inventoryPressure() {
		t.Fatal("weight")
	}
	b[0].def.weight = 0
	s.bags[s.selected.ObjectID] = append(b, held{})
	if !s.inventoryPressure() {
		t.Fatal("slots")
	}
}

// Exercise an actual kill and autoloot, a refused visit, one NPC sale
// through the normal packet handler, return to combat and readmission.
func testUnload(t *testing.T, w *worldTrio, field point, spawn func(int32, int32, point) *npc, equipped func(*play) int32) {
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
	g.autoLoot = true
	g.shops = nil
	c := g.classes[12]
	c.maxLoad = 1000
	g.classes[12] = c
	shop := field
	shop.x += 1400
	vendor := spawn(30101, 0, shop)
	vendor.data.Type = "Merchant"
	const menu = `<html><a action="bypass -h npc_%objectId%_Sell">Sell</a></html>`
	vendor.data.pages[0] = menu
	g.defs[6801] = discardHelmet()
	mob := spawn(20322, 52, field)
	mob.data.Reward.XP = 25
	mob.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 6801, Min: 1, Max: 1, Chance: 100}}}}
	_, err := g.db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$1,pos_y=$2,pos_z=$3 WHERE object_id=(SELECT actor FROM world_one_starters WHERE slot=4)", field.x, field.y, field.z)
	must(err)
	must(w.refresh(ctx))
	s := w.members[3]
	var p *huntingParty
	for _, party := range w.parties {
		if party.members[0] == s {
			p = party
		}
	}
	if p == nil || len(w.campus.buyers) != 1 {
		t.Fatal("vendor or party unavailable")
	}
	now := time.Now()
	tick := func() { t.Helper(); now = now.Add(500 * time.Millisecond); must(p.pulse(now)) }
	start, cash := s.selected.Xp, s.count(57)
	for range 120 {
		tick()
		if p.trip != nil && p.trip.step.sale != nil {
			break
		}
	}
	if p.trip == nil || p.trip.step.sale == nil || s.count(6801) != 1 || s.selected.Xp <= start {
		t.Fatal("no sale planned", s.count(6801), s.selected.Xp-start, s.base().maxLoad, s.inventoryPressure(), len(s.lootPlan(&w.campus).Sell), mob.hp)
	}
	vendor.data.pages[0] = "<html></html>"
	for range 190 {
		tick()
		if p.trip == nil {
			break
		}
	}
	if p.trip != nil || cash != s.count(57) || s.count(6801) != 1 {
		t.Fatal("refusal changed inventory")
	}
	vendor.data.pages[0] = menu
	for range 30 {
		tick()
		if p.trip != nil {
			t.Fatal("immediate retry")
		}
	}
	var sale *lootSale
	for range 400 {
		tick()
		if p.trip != nil && p.trip.step.sale != nil {
			sale = p.trip.step.sale
		}
		if sale != nil && p.trip == nil {
			break
		}
	}
	if sale == nil || !sale.sent || s.count(6801) != 0 || s.count(57) != cash+50 || distance3(position(s.selected), field) > 240 || s.inventoryPressure() {
		t.Fatal("sale failed", s.count(57), s.count(6801), position(s.selected), s.inventoryPressure())
	}
	must(sale.execute(s, vendor))
	mob.data.Groups = nil
	mob.revive = now
	xp := s.selected.Xp
	for range 90 {
		tick()
		if s.selected.Xp > xp {
			break
		}
	}
	if s.selected.Xp <= xp {
		t.Fatal("hunt did not resume")
	}
	must(w.close())
	must(w.refresh(ctx))
	s = w.members[3]
	if s.count(57) != cash+50 || s.count(6801) != 0 || equipped(s) != 6103 || s.selected.Xp <= xp {
		t.Fatal("sale re-entry", s.count(57), s.count(6801), equipped(s))
	}
	t.Log("unload refused then sold once, hunt resumed, persisted", cash, s.count(57), s.selected.Xp-start)
}
