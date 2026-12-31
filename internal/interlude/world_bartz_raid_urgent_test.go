package interlude

import "testing"

func testBartzUrgentStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_URGENT", "1")
	t.Setenv("TEST_TRIO_RAID_BUY", "1")
	t.Setenv("L2SOLO_BARTZ_URGENT", "1")
	t.Setenv("TEST_TRIO_MASS", "")
	t.Setenv("L2SOLO_BARTZ_MASS", "")
	testBartzRaidStorage(t, g)
}

func TestBartzUrgentBudget(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_URGENT", "1")
	for _, tc := range []struct {
		member           int
		cash, tax, shots int32
		total            int64
	}{
		{0, 12069, 0, 0, 0}, {0, 12070, 0, 10, 70}, {0, 12149, 0, 10, 70}, {0, 12150, 0, 50, 150},
		{1, 12139, 100, 0, 0}, {1, 12140, 100, 10, 140},
		{2, 12089, 0, 0, 0}, {2, 12090, 0, 20, 90}, {2, 12250, 0, 100, 250},
	} {
		w, n := raidShopWorld(t)
		w.g.tax = map[int32]int32{n.id: tc.tax}
		s := w.members[tc.member]
		s.bag()[1].Quantity = tc.cash
		c := s.raidMerchant()
		if c.items[1].count != tc.shots || c.total != tc.total || c.urgent != (tc.shots > 0 && tc.shots < 50) || tc.shots > 0 && c.items[0].count != 5 || s.count(57) != tc.cash {
			t.Fatalf("%+v got %+v", tc, c)
		}
	}
}

func TestBartzUrgentStocks(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_URGENT", "1")
	w, _ := raidShopWorld(t)
	s := w.members[2]
	s.bag()[1].Quantity = 12072
	s.shots.loaded[1] = 1835
	s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 1835, 9901, 7), peerPiece(s, 1835, 9902, 1), peerPiece(s, 2509, 9903, 50))
	if c := s.raidMerchant(); !c.urgent || c.items[1].count != 11 || c.total != 72 {
		t.Fatal("loaded shot and split stacks", c)
	}
	s.bag()[2].Quantity++
	if c := s.raidMerchant(); c.items[1].count != 0 || c.urgent {
		t.Fatal("already five shots", c)
	}
	s.bags[s.actor.id] = s.bag()[:2]
	s.bag()[0].def.bow = true
	s.bag()[0].def.weaponType = "BOW"
	s.shots.loaded[1] = 0
	s.bag()[1].Quantity = 12139
	if c := s.raidMerchant(); c.lines != 0 {
		t.Fatal("dropped arrows", c)
	}
	s.bag()[1].Quantity++
	if c := s.raidMerchant(); !c.urgent || c.total != 140 || c.items[2].count != 50 {
		t.Fatal("complete bow order", c)
	}
}

func TestBartzUrgentFullFirst(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_URGENT", "1")
	w, n := raidShopWorld(t)
	s := w.members[0]
	s.bag()[1].Quantity = 12100
	price := int32(1)
	w.g.shops[90] = storeList{NPCs: []int32{n.data.ID}, Items: []product{{ID: 1060}, {ID: 2509, Price: &price}}}
	n.data.pages[0] += `<a action="bypass -h npc_%objectId%_Buy 90">Buy</a>`
	if c := s.raidMerchant(); c.list != 90 || c.urgent || c.total != 100 || c.items[1].count != 50 {
		t.Fatal("prefer full order over cheaper small one", c)
	}
}

func TestBartzUrgentRefusal(t *testing.T) {
	for _, mode := range []string{"off", "buy", "world", "qa", "local", "guest", "foreign", "distance", "geo", "menu", "weight", "grade", "cost", "slots"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_URGENT", "1")
			w, n := raidShopWorld(t)
			s := w.members[0]
			s.bag()[1].Quantity = 12070
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_URGENT", "")
			case "buy":
				t.Setenv("L2SOLO_BARTZ_RAID_BUY", "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				s.qaPilot = true
			case "local":
				s.localMapBot = true
			case "guest":
				s.actor.mapBot = false
			case "foreign":
				s.bag()[1].CharacterID++
			case "distance":
				n.x += 200
			case "geo":
				w.g.geo = &region{tiles: map[[2]int32]*region{}}
			case "menu":
				n.data.pages = nil
			case "weight":
				d := w.g.defs[2509]
				d.weight = 1 << 29
				w.g.defs[2509] = d
			case "grade":
				s.bag()[0].def.grade = "S"
			case "cost":
				s.bag()[0].def.sps = 61
			case "slots":
				for i := int32(0); i < 77; i++ {
					s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 1, 9950+i, 1))
				}
			}
			if c := s.raidMerchant(); c.lines != 0 || s.count(57) != 12070 {
				t.Fatal("unsafe cart", c)
			}
		})
	}
}
