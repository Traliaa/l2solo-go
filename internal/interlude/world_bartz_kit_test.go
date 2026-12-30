package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func kitArmor(slot, defense int32) itemDef {
	return itemDef{kind: 1, category: 1, slot: slot, price: defense * 10, heavy: true,
		stats: map[string]int32{"pDef": defense}, weight: 20}
}

func TestBartzKitSlotAndSet(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR", "")
	t.Setenv("L2SOLO_BARTZ_KIT", "")
	top := kitArmor(10, 30)
	top.enchant = &enchantGear{set: &setBonus{pieces: [5]int32{1, 2, 5}}}
	s := bartzGearFixture(0, top, kitArmor(11, 12), kitArmor(11, 20), kitArmor(10, 100), kitArmor(6, 8))
	b := s.bag()
	b[0].EquippedSlot = 10
	if s.gearUpgrade() != 4 {
		t.Fatal("legacy upgrade changed")
	}
	t.Setenv("L2SOLO_BARTZ_KIT", "1")
	if s.gearUpgrade() != 2 {
		t.Fatal("choose the matching legs for the vacant slot")
	}
	b[1].EquippedSlot = 11
	if s.gearUpgrade() != 5 || s.candidateScore()(3) > 0 || s.candidateScore()(4) > 0 {
		t.Fatal("would break matching chest and legs")
	}
	b[4].EquippedSlot = 6
	if s.gearUpgrade() != 0 {
		t.Fatal("completed set should be stable")
	}
	s.worldBot = false
	if s.gearUpgrade() != 4 {
		t.Fatal("affected a player")
	}
	s.worldBot = true
	s.game.server.ID = 2
	if s.gearUpgrade() != 4 {
		t.Fatal("affected another world")
	}
}

func TestBartzKitDisplacement(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_KIT", "1")
	full := kitArmor(10, 50)
	full.mask = 0x8000
	s := bartzGearFixture(0, kitArmor(10, 30), kitArmor(11, 20), full)
	b := s.bag()
	b[0].EquippedSlot, b[1].EquippedSlot = 10, 11
	if s.gearUpgrade() != 0 {
		t.Fatal("full armor must improve both slots together")
	}
	b[2].def.stats["pDef"]++
	if s.gearUpgrade() != 3 {
		t.Fatal("profitable full armor")
	}
	b[1].EnchantLevel = 1
	if s.gearUpgrade() != 0 {
		t.Fatal("lost enchanted lower piece")
	}
	b[0].EquippedSlot, b[1].EquippedSlot, b[2].EquippedSlot = -1, -1, 10
	if s.gearUpgrade() != 0 {
		t.Fatal("legs would displace full armor")
	}
	shield := itemDef{slot: 8, kind: 1, price: 250, stats: map[string]int32{"rShld": 20, "sDef": 200}}
	tank := bartzGearFixture(90, shield, bartzTestWeapon("DUAL", 100), bartzTestWeapon("SWORD", 50))
	tank.bag()[1].EquippedSlot = 7
	if tank.candidateScore()(1) > 0 || tank.candidateScore()(2) > 0 {
		t.Fatal("unsupported tank weapon or blocked shield")
	}
	tank.bag()[1].EquippedSlot, tank.bag()[2].EquippedSlot = -1, 7
	if tank.gearUpgrade() != 1 {
		t.Fatal("missing shield with one-handed weapon")
	}
}

func TestBartzKitPairFit(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_KIT", "1")
	ring := func(power int32) itemDef {
		return itemDef{slot: 4, mask: 48, category: 2, price: power * 10, stats: map[string]int32{"mDef": power}}
	}
	s := bartzGearFixture(0, ring(30), ring(10), ring(20))
	b := s.bag()
	b[0].EquippedSlot, b[1].EquippedSlot = 4, 5
	if s.gearUpgrade() != 3 {
		t.Fatal("second ring is weaker")
	}
	calls := 0
	err := s.wearUpgrade(3, func(p packet) error {
		calls++
		switch calls {
		case 1:
			if p[0] != 0x11 || le.Uint32(p[1:]) != 5 {
				t.Fatal("wrong unequip", p)
			}
			b[1].EquippedSlot = -1
		case 2:
			// Refuse UseItem to exercise restoration.
		case 3:
			if p[0] != 0x14 || le.Uint32(p[1:]) != 2 {
				t.Fatal("wrong restore", p)
			}
			b[1].EquippedSlot = 5
		}
		return nil
	})
	if err != nil || calls != 3 || b[0].EquippedSlot != 4 || b[1].EquippedSlot != 5 || s.gearUpgrade() != 0 {
		t.Fatal("restore after refusal", err, calls)
	}
}

func TestBartzKitMerchant(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_KIT", "1")
	t.Setenv("L2SOLO_BARTZ_STOCK", "")
	s := stockHunter(t, 4000, 0)
	t.Cleanup(s.leave)
	n := &npc{id: 71, data: &npcData{ID: 30101, Type: "Merchant", pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 89">`}}}
	s.game.npcs = cells{cellID(n.point): {n}}
	s.game.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 11}, {ID: 12}, {ID: 13}, {ID: 14}, {ID: 15}}}}
	s.game.tax = map[int32]int32{71: 10}
	for i := int32(11); i <= 15; i++ {
		d := kitArmor(10, 50+i)
		switch i {
		case 12:
			d.price = 1000 // over reserve after tax
		case 13:
			d.weight = 800
		case 14:
			d.grade = "D"
		case 15:
			d.heavy, d.robe = false, true
		}
		s.game.defs[i] = d
	}
	var m courseMap
	m.index(s.game)
	now := time.Now()
	step := s.supplyStep(&m, now)
	if step.npc != 30101 || step.list != 89 || step.buy.id != 11 || step.buy.price != 671 || !s.canBuySupply(step.buy) {
		t.Fatal("invalid quote", step)
	}
	s.bag()[0].Quantity = 3670
	if s.canBuySupply(step.buy) {
		t.Fatal("money changed en route")
	}
	s.bag()[0].Quantity++
	if !s.canBuySupply(step.buy) {
		t.Fatal("exact reserve")
	}
	original := s.bag()
	s.bags[1] = append(original, make(bag, 73)...)
	if s.canBuySupply(step.buy) {
		t.Fatal("would trigger immediate unloading")
	}
	s.bags[1] = original
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{CharacterID: 1, ItemID: 11, ObjectID: 18, Quantity: 1, EquippedSlot: -1}, s.game.defs[11]})
	if s.canBuySupply(step.buy) || s.gearUpgrade() != 18 || s.supplyStep(&m, now.Add(time.Minute)).buy.id != 0 {
		t.Fatal("pending upgrade must precede further purchases")
	}
	s.bag()[1].EquippedSlot = 10
	if s.canBuySupply(step.buy) {
		t.Fatal("duplicate purchase after equip")
	}
}

func TestBartzKitReserve(t *testing.T) {
	s, _ := shotHunter(t, 0, "")
	t.Cleanup(s.leave)
	s.bag()[0].Quantity = 4000
	addHuntShot(s, 1835, 25, "", "SoulShots")
	if s.kitBudget() != 850 {
		t.Fatal("reserve for missing 75 shots", s.kitBudget())
	}
	s.bag()[0].Quantity = 100000
	if s.kitBudget() != 50000 {
		t.Fatal("half the wallet")
	}
}

func TestBartzKitUnload(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_KIT", "1")
	s := stockHunter(t, 5000, 0)
	t.Cleanup(s.leave)
	m := &courseMap{drops: map[int32][]int32{6801: {20322}}}
	d := discardHelmet()
	d.weight, d.grade = 100, ""
	s.game.defs[6801] = d
	add := func(id, object, slot int32, def itemDef) {
		s.bags[1] = append(s.bag(), held{storage.InterludeItem{CharacterID: 1, ItemID: id, ObjectID: object, Quantity: 1, EquippedSlot: slot}, def})
	}
	helmet := kitArmor(6, 50)
	helmet.grade = "C"
	add(6601, 10, 6, helmet)
	add(6801, 11, -1, d)
	add(6801, 12, -1, d)
	if len(s.lootPlan(m).Sell) != 0 {
		t.Fatal("unnecessary sale")
	}
	for i := int32(13); i <= 18; i++ {
		add(6801, i, -1, d)
	}
	plan := s.lootPlan(m)
	if len(plan.Sell) != 1 || plan.Sell[0].Instance != 12 {
		t.Fatal("keep spare and stop at sufficient capacity", plan.Sell)
	}
	original := s.bag()
	s.bags[1] = append(original, make(bag, 69)...)
	if got := len(s.lootPlan(m).Sell); got != 5 {
		t.Fatal("maximum five duplicates per visit", got)
	}
	s.bags[1] = original
	for _, change := range []func(*itemDef){
		func(d *itemDef) { d.temporary = true },
		func(d *itemDef) { d.price = 5001 },
		func(d *itemDef) { d.category = 3 },
		func(d *itemDef) { d.shotSkill = 2039 },
		func(d *itemDef) { d.potion = &potionEffect{} },
	} {
		for i := 3; i < len(s.bag()); i++ {
			s.bag()[i].def = d
			change(&s.bag()[i].def)
		}
		if len(s.lootPlan(m).Sell) != 0 {
			t.Fatal("protected item or last spare selected")
		}
	}
}
