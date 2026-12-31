package interlude

import (
	"testing"
	"time"
)

func shotTradeWorld(t *testing.T, grade string) (*worldTrio, *play) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_SHOT_TRADE", "1")
	w, s, _ := stallWorld(t, 30)
	raidKitFixture(w.g)
	d := w.g.defs[1]
	d.grade = grade
	w.g.defs[1] = d
	weapon := peerPiece(s, 1, 77, 1)
	weapon.EquippedSlot = 7
	s.bags[s.actor.id] = bag{weapon}
	return w, s
}

func tradeShotStack(s *play, id, qty int32, grade, handler string) held {
	s.game.defs[id] = itemDef{slot: -1, stackable: true, price: 10, weight: 1, handler: handler, shotSkill: 2039, grade: grade}
	return peerPiece(s, id, id+10000, qty)
}

func TestBartzGiranShotTradeGrades(t *testing.T) {
	now := time.Now()
	for i, grade := range []string{"NONE", "D", "C", "B", "A", "S"} {
		weapon := "NONE"
		if i == 0 {
			weapon = "D"
		}
		w, s := shotTradeWorld(t, weapon)
		for k, id := range []int32{[]int32{1835, 1463, 1464, 1465, 1466, 1467}[i], 2509 + int32(i), 3947 + int32(i)} {
			v := tradeShotStack(s, id, 20, grade, []string{"SoulShots", "SpiritShot", "BlessedSpiritShot"}[k])
			s.bags[s.actor.id] = append(s.bag()[:1], v)
			mode, lines := w.stallList(s, now)
			if mode != 1 || len(lines) != 1 || lines[0] != (goodsLine{item: id, object: v.ObjectID, qty: 20, price: 9}) || len(w.giranLots(s, now)) != 0 || s.count(id) != 20 {
				t.Fatal(id, mode, lines)
			}
			s.bag()[1].Quantity = 19
			if _, lots := w.stallList(s, now); len(lots) != 0 {
				t.Fatal("small lot", id)
			}
			s.bag()[1].Quantity = 145
			if _, lots := w.stallList(s, now); len(lots) != 1 || lots[0].qty != 100 {
				t.Fatal("cap", id, lots)
			}
			s.bag()[0].def.grade = grade
			if mode, _ := w.stallList(s, now); mode == 1 {
				t.Fatal("weapon", id)
			}
			s.bag()[0].def.grade = weapon
		}
	}
}

func TestBartzGiranShotTradeReserves(t *testing.T) {
	now := time.Now()
	w, s := shotTradeWorld(t, "C")
	w.g.classes[12] = w.g.classes[0]
	s.selected.ClassID = 12
	for _, tt := range []struct {
		id             int32
		grade, handler string
	}{
		{2511, "C", "SpiritShot"}, {3949, "C", "BlessedSpiritShot"}, {1464, "C", "SoulShots"}, {2510, "D", "SpiritShot"}, {3947, "", "BlessedSpiritShot"},
	} {
		s.shots.auto[2], s.shots.loaded[2] = 2510, 3947
		v := tradeShotStack(s, tt.id, 3019, tt.grade, tt.handler)
		s.bags[s.actor.id] = append(s.bag()[:1], v)
		if mode, _ := w.stallList(s, now); mode == 1 {
			t.Fatal("reserve", tt)
		}
		s.bag()[1].Quantity = 3020
		if _, lines := w.stallList(s, now); len(lines) != 1 || lines[0].qty != 20 {
			t.Fatal("excess", tt, lines)
		}
	}
}

func TestBartzGiranShotTradeGuards(t *testing.T) {
	now := time.Now()
	for name, setup := range map[string]func(*worldTrio, *play){
		"off":               func(w *worldTrio, s *play) { t.Setenv("L2SOLO_BARTZ_SHOT_TRADE", "") },
		"world":             func(w *worldTrio, s *play) { w.g.server.ID = 2 },
		"QA":                func(w *worldTrio, s *play) { s.qaPilot = true },
		"rod":               func(w *worldTrio, s *play) { s.bag()[0].def.nonCombatRod = true },
		"weapon grade":      func(w *worldTrio, s *play) { s.bag()[0].def.grade = "S80" },
		"unarmed":           func(w *worldTrio, s *play) { s.bag()[0].EquippedSlot = -1 },
		"owner":             func(w *worldTrio, s *play) { s.bag()[1].CharacterID++ },
		"active expedition": func(w *worldTrio, s *play) { w.clanPlans.run = &bartzClanRun{members: [3]int32{10, s.actor.id, 11}} },
		"grade":             func(w *worldTrio, s *play) { s.bag()[1].def.grade = "S84" },
		"handler":           func(w *worldTrio, s *play) { s.bag()[1].def.handler = "BlessedSpiritShot" },
		"skill":             func(w *worldTrio, s *play) { s.bag()[1].def.shotSkill = 0 },
		"protected":         func(w *worldTrio, s *play) { s.bag()[1].def.noDestroy = true },
		"acquired": func(w *worldTrio, s *play) {
			w.peerTrade.bought = map[[2]int32]time.Time{{s.actor.id, 1463}: now.Add(time.Minute)}
		},
		"ingredient": func(w *worldTrio, s *play) { w.campus.ingredients = map[int32]bool{1463: true} },
	} {
		t.Run(name, func(t *testing.T) {
			w, s := shotTradeWorld(t, "NONE")
			s.bags[s.actor.id] = append(s.bag(), tradeShotStack(s, 1463, 100, "D", "SoulShots"))
			setup(w, s)
			if mode, lines := w.stallList(s, now); mode == 1 {
				t.Fatal(lines)
			}
		})
	}
	w, s := shotTradeWorld(t, "NONE")
	s.bags[s.actor.id] = append(s.bag(), tradeShotStack(s, 1463, 100, "D", "SoulShots"))
	mode, lines := w.stallList(s, now)
	if mode != 1 || len(lines) != 1 {
		t.Fatal("missing proposal")
	}
	s.shots.auto[1] = 1463
	if got := w.tradeShotQuantity(s, s.bag()[1]); got != 0 {
		t.Fatal("stale auto consumption", got)
	}
	s.shots.auto[1] = 0
	// No database in this fixture: no proof of ownership history.
	if err := w.admitGiranStall(s, mode, lines, now); err != nil || s.store != nil || s.count(1463) != 100 {
		t.Fatal("ledger unavailable", err)
	}
}

func testShotTradeStorage(t *testing.T, w *worldTrio, s, p *play) {
	t.Helper()
	now := time.Now()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mode, lines := w.stallList(s, now)
	if mode != 1 || len(lines) != 2 || len(w.giranLots(s, now)) != 1 {
		t.Fatal("expected personal and former clan stack before receipt check", lines)
	}
	// An auto-use change between preparation and publication makes the
	// previously spare stack active, even with no clan record for it.
	s.shots.auto[1] = 1463
	must(w.admitGiranStall(s, mode, lines, now.Add(-time.Millisecond)))
	if s.store != nil {
		t.Fatal("published stale auto stack or old issue")
	}
	s.shots.auto[1] = 0
	must(w.market(now))
	obj := s.itemObject(1463)
	if s.store == nil || s.store.mode != 1 || len(s.store.lines) != 1 || s.store.lines[0] != (goodsLine{item: 1463, object: obj, qty: 100, price: 9}) || s.count(1463) != 130 {
		t.Fatal("wrong shot stall", s.store)
	}
	must(p.syncPeers())
	p.target = s.actor.id
	must(p.selectPeer(p.peers[p.target]))
	if p.viewedStore != s.store {
		t.Fatal("shot store invisible")
	}
	testStoreOrder(t, w, p, packet{0x79}.ints(p.target, 1, obj, 100, 9), now)
	must(s.loadBags(t.Context()))
	must(p.loadBags(t.Context()))
	if s.store != nil || s.count(1463) != 30 || s.count(1835) != 3005 || s.count(2510) != 70 || s.count(57) != 900 || p.count(57) != 49100 || p.count(1463) != 100 || p.count(2510) != 0 {
		t.Fatal("shot settlement", s.count(1463), s.count(1835), s.count(2510), s.count(57), p.count(57), p.count(1463))
	}
	t.Log("sold 100 D soulshots at 9; retained 30, all 3005 active NG shots and 70 old clan-issued D spiritshots")
}
