package interlude

import (
	"testing"

	"l2solo/internal/storage"
)

func bartzGearFixture(class int32, items ...itemDef) *play {
	g := &Game{}
	g.server.ID = 1
	g.defs = itemDefs{}
	s := &play{game: g, selected: &character{ObjectID: 1, ClassID: class}, bags: map[int32]bag{}}
	s.worldBot = true
	for i, d := range items {
		id := int32(i + 1)
		g.defs[id] = d
		v := storage.InterludeItem{CharacterID: 1, ItemID: id, ObjectID: id, Quantity: 1, EquippedSlot: -1}
		s.bags[1] = append(s.bags[1], held{InterludeItem: v, def: d})
	}
	return s
}

func bartzTestWeapon(kind string, atk int32) itemDef {
	d := itemDef{slot: 7, mask: 128, weaponType: kind, price: atk * 10,
		stats: map[string]int32{"pAtk": atk, "mAtk": atk, "pAtkSpd": 300, "pAtkRange": 40}}
	if kind == "BOW" || kind == "DUAL" {
		d.mask = 16384
		d.bow = kind == "BOW"
	}
	return d
}

func TestBartzGearOptIn(t *testing.T) {
	s := bartzGearFixture(88, bartzTestWeapon("DAGGER", 100), bartzTestWeapon("SWORD", 50), bartzTestWeapon("DUAL", 40))
	t.Setenv("L2SOLO_BARTZ_GEAR", "")
	if s.gearUpgrade() != 1 {
		t.Fatal("legacy score changed")
	}
	t.Setenv("L2SOLO_BARTZ_GEAR", "1")
	if s.gearUpgrade() != 3 || s.candidateScore()(1) != 0 || s.candidateScore()(3) <= s.candidateScore()(2) {
		t.Fatal("Duelist should prefer duals in bag and market")
	}
	s.game.server.ID = 2
	if s.gearUpgrade() != 1 {
		t.Fatal("changed another server")
	}
	s.game.server.ID = 1
	s.worldBot = false
	if s.gearUpgrade() != 1 {
		t.Fatal("changed a regular player")
	}
}

func TestBartzGearClassAndSlot(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR", "1")
	shield := itemDef{slot: 8, kind: 1, stats: map[string]int32{"rShld": 20, "sDef": 200}}
	heavy := itemDef{slot: 10, kind: 1, heavy: true, stats: map[string]int32{"pDef": 100}}
	robe := itemDef{slot: 10, kind: 1, robe: true, stats: map[string]int32{"pDef": 30}}
	light := itemDef{slot: 11, kind: 1, light: true, stats: map[string]int32{"pDef": 35}}
	twoHand := bartzTestWeapon("SWORD", 80)
	twoHand.mask = 16384
	tank := bartzGearFixture(90, shield, heavy, robe, twoHand, bartzTestWeapon("BLUNT", 10))
	if tank.gearUpgrade() != 5 || tank.candidateScore()(4) != 0 {
		t.Fatal("tank should prioritize one-handed weapon")
	}
	tank.bag()[4].EquippedSlot = 7
	if tank.gearUpgrade() != 2 {
		t.Fatal("chest before shield")
	}
	mage := bartzGearFixture(105, shield, heavy, robe, light)
	if mage.gearUpgrade() != 3 {
		t.Fatal("elven mage should choose robe")
	}
	rogue := bartzGearFixture(36, heavy, light, shield)
	if rogue.gearUpgrade() != 2 {
		t.Fatal("dagger class should choose light armor")
	}
	rogue.bag()[0].EquippedSlot = 10
	rogue.bag()[0].def.mask = 0x8000
	if rogue.gearUpgrade() != 0 {
		t.Fatal("legs would displace a full suit")
	}
}

func TestBartzGearGuards(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR", "1")
	high := bartzTestWeapon("BOW", 100)
	high.grade = "S80"
	quest := bartzTestWeapon("BOW", 80)
	quest.category = 3
	s := bartzGearFixture(24, high, quest, bartzTestWeapon("BOW", 40), bartzTestWeapon("CROSSBOW", 200))
	if s.gearUpgrade() != 0 {
		t.Fatal("missing arrows")
	}
	s.game.defs[5] = itemDef{slot: -1, arrow: true}
	s.bags[1] = append(s.bags[1], held{def: s.game.defs[5], InterludeItem: storage.InterludeItem{Quantity: 1, EquippedSlot: -1}})
	if s.gearUpgrade() != 3 {
		t.Fatal("CT0 bow and matching arrows")
	}
	s = bartzGearFixture(55, bartzTestWeapon("BLUNT", 20), bartzTestWeapon("BLUNT", 25))
	s.bag()[0].EquippedSlot = 7
	s.bag()[0].EnchantLevel = 5
	if s.gearUpgrade() != 0 {
		t.Fatal("lost enchant premium")
	}
	s.bag()[0].EnchantLevel = 0
	if s.gearUpgrade() != 2 {
		t.Fatal("expected improvement")
	}
}

func TestBartzGearPairedSlots(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR", "1")
	for slot, mask := range map[int32]int32{1: 6, 4: 48} {
		pair := func(power int32) itemDef {
			return itemDef{slot: slot, mask: mask, category: 2, price: power * 10, stats: map[string]int32{"mDef": power}}
		}
		s := bartzGearFixture(0, pair(30), pair(10), pair(20))
		s.bag()[0].EquippedSlot = slot
		if s.gearUpgrade() != 3 {
			t.Fatal("fill the vacant slot")
		}
		s.bag()[1].EquippedSlot = slot + 1
		if s.gearUpgrade() != 0 {
			t.Fatal("UseItem would replace the stronger first piece")
		}
	}
}

func TestBartzGearDisplacedQuestItem(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR", "1")
	full := itemDef{slot: 10, mask: 0x8000, kind: 1, heavy: true, stats: map[string]int32{"pDef": 100}}
	for _, d := range []itemDef{full, bartzTestWeapon("DUAL", 100)} {
		s := bartzGearFixture(2, d, itemDef{slot: d.slot + 1, category: 3})
		s.bag()[1].EquippedSlot = d.slot + 1
		if s.gearUpgrade() != 0 {
			t.Fatal("would displace a quest item", d.slot)
		}
	}
}
