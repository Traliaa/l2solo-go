package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQAKnightShieldOffer(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "0")
	now := time.Now()
	for _, mode := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_GEAR", mode)
		for _, path := range qaPaths[:3] {
			s := qaMidHunter(t, path)
			s.selected.Xp = 2400
			tpl := s.game.classes[path.first]
			tpl.maxLoad = 5000
			s.game.classes[path.first] = tpl
			// CT0 Leather Shield, merchant 30002, list 3000200.
			shield := itemDef{kind: 1, slot: 8, mask: 256, price: 30, weight: 1430, stats: map[string]int32{"rShld": 20, "sDef": 47}}
			n := &npc{id: 71, point: position(s.selected), data: &npcData{Type: "Merchant", ID: 30002, pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 3000200">`}}}
			s.game.defs[18] = shield
			s.game.shops = map[int32]storeList{3000200: {NPCs: []int32{30002}, Items: []product{{ID: 18}}}}
			s.game.tax = map[int32]int32{n.id: 10}
			m := &courseMap{qaEquipment: true}
			m.indexVendor(s.game, n)
			main := held{storage.InterludeItem{ItemID: 1, ObjectID: 3, Quantity: 1, EquippedSlot: 7}, bartzTestWeapon("SWORD", 20)}
			s.bags[1] = append(s.bags[1], main)
			s.findItem(57).Quantity = 65
			if s.qaSupplies(m, now).restock != nil {
				t.Fatal("half purse")
			}
			s.findItem(57).Quantity++
			step := s.qaSupplies(m, now)
			if step.buy != (offer{id: 18, price: 33, count: 1}) || step.restock == nil || step.restock.vendor != n || !s.canBuySupply(step.buy) {
				t.Fatal(mode, path.name, step.buy)
			}
			s.bags[1][1].def.mask = 16384
			if s.qaSupplies(m, now).restock != nil || s.canBuySupply(step.buy) {
				t.Fatal("two-handed conflict")
			}
			s.bags[1][1].def.mask = 128
			s.journal[212] = 1
			if s.qaSupplies(m, now).restock != nil {
				t.Fatal("trial purchase")
			}
			s.journal[212] = 0
			s.bags[1] = append(s.bags[1], held{storage.InterludeItem{ItemID: 18, ObjectID: 4, Quantity: 1, EquippedSlot: -1}, shield})
			if s.gearUpgrade() != 4 || s.qaSupplies(m, now).restock != nil {
				t.Fatal("owned shield")
			}
			s.bags[1][2].EquippedSlot = 8
			if !s.qaShieldEquipped() || s.gearUpgrade() != 0 || s.qaSupplies(m, now).restock != nil {
				t.Fatal("equipped shield")
			}
			twoHand := bartzTestWeapon("SWORD", 150)
			twoHand.mask = 16384
			s.bags[1] = append(s.bags[1], held{storage.InterludeItem{ItemID: 10, ObjectID: 5, Quantity: 1, EquippedSlot: -1}, twoHand})
			if s.gearUpgrade() != 0 {
				t.Fatal("lost shield")
			}
			if path.first != 4 {
				s.qaPilot = false
				if s.gearUpgrade() != 5 {
					t.Fatal("ordinary policy changed", path.name, mode)
				}
			}
		}
	}
}

func TestQAStingGear(t *testing.T) {
	s := qaMidHunter(t, qaPaths[2])
	s.selected.ClassID, s.selected.Xp = 33, 4000
	s.learned = []skillDefinition{qaStingLessons(t)[12].Def}
	equipTestWeapon(s, bartzTestWeapon("SWORD", 50))
	s.game.defs[10] = bartzTestWeapon("BLUNT", 80)
	s.game.defs[11] = bartzTestWeapon("SWORD", 55)
	for _, mode := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_GEAR", mode)
		score := s.candidateScore()
		if score(10) != 0 || score(11) <= 0 {
			t.Fatal("lost Sting or blocked upgrade", mode)
		}
		s.learned = nil
		if s.candidateScore()(10) <= 0 {
			t.Fatal("missing fallback", mode)
		}
		s.learned = []skillDefinition{qaStingLessons(t)[12].Def}
	}
}

func TestQAKnightRecoverHands(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_GEAR", mode)
		for _, path := range qaPaths[:3] {
			for _, class := range []int32{path.first, path.second} {
				for _, kind := range []string{"SWORD", "BLUNT"} {
					if kind == "BLUNT" && path.first != 32 {
						continue
					}
					s := qaMidHunter(t, path)
					s.selected.ClassID = class
					s.selected.Xp = 2400
					if class == path.second {
						s.selected.Xp = 4000
					}
					old := bartzTestWeapon(kind, 100)
					if kind == "SWORD" {
						old.mask = 16384
					}
					sword := bartzTestWeapon("SWORD", 80)
					shield := itemDef{kind: 1, slot: 8, mask: 256, price: 30, stats: map[string]int32{"rShld": 20, "sDef": 47}}
					add := func(id, slot int32, d itemDef) {
						s.game.defs[id] = d
						s.bags[1] = append(s.bags[1], held{storage.InterludeItem{ItemID: id, ObjectID: id, Quantity: 1, EquippedSlot: slot}, d})
					}
					add(10, 7, old)
					add(11, -1, sword)
					if s.gearUpgrade() != 0 {
						t.Fatal("unnecessary downgrade", mode, class, kind)
					}
					if kind == "SWORD" {
						add(18, -1, shield)
					} else {
						tpl := s.game.classes[class]
						tpl.training = qaStingLessons(t)[:1]
						s.game.classes[class] = tpl
					}
					if s.candidateScore()(11) > 0 {
						t.Fatal("buying weaker sword")
					}
					s.findItem(11).def.grade = "B"
					if s.gearUpgrade() != 0 {
						t.Fatal("wrong grade")
					}
					s.findItem(11).def.grade = ""
					use := func(want int32) {
						t.Helper()
						id := s.gearUpgrade()
						if id != want {
							t.Fatal("upgrade", mode, class, kind, id, want)
						}
						sent := 0
						err := s.wearUpgrade(id, func(p packet) error {
							sent++
							if string(p) != string(packet{0x14}.ints(want, 0)) {
								t.Fatal("unexpected command", p)
							}
							// Simulate the confirmed UseItem slot replacement in the same bag.
							selected := s.findItem(want)
							for i, v := range s.bag() {
								if v.EquippedSlot == selected.def.slot {
									s.bag()[i].EquippedSlot = -1
								}
							}
							selected.EquippedSlot = selected.def.slot
							return nil
						})
						if err != nil || sent != 1 {
							t.Fatal(err, sent)
						}
					}
					use(11)
					if kind == "SWORD" {
						use(18)
						if !s.qaShieldEquipped() {
							t.Fatal("no shield")
						}
					}
					if s.gearUpgrade() != 0 || s.bag()[1].EquippedSlot != -1 || s.bag()[2].EquippedSlot != 7 {
						t.Fatal("oscillation", mode, class, kind)
					}
				}
			}
		}
	}
}
