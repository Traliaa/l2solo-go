package interlude

import (
	"testing"
	"time"
)

func raidShopWorld(t *testing.T) (*worldTrio, *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_RAID_BUY", "1")
	w, _ := stockedRaid(t, 500)
	g := w.g
	g.defs[57] = itemDef{slot: -1, stackable: true}
	g.defs[17] = itemDef{slot: -1, stackable: true, arrow: true, price: 1}
	for id, price := range map[int32]int32{1060: 10, 1835: 2, 2509: 2} {
		d := g.defs[id]
		d.price = price
		g.defs[id] = d
	}
	n := &npc{id: 71, data: &npcData{ID: 30101, Type: "Merchant", pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 89">Buy</a>`}}, point: point{spawnX + 60, spawnY, spawnZ}}
	g.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 1060}, {ID: 1835}, {ID: 2509}, {ID: 17}}}}
	for _, s := range w.members {
		s.visible[n.id] = n
		s.bags[s.actor.id] = bag{s.bag()[0], peerPiece(s, 57, 1000+s.actor.id, 100000)}
	}
	return w, n
}

func TestBartzRaidBuyCart(t *testing.T) {
	w, n := raidShopWorld(t)
	for _, s := range w.members {
		c := s.raidMerchant()
		if c.vendor != n || c.list != 89 || c.lines != 2 || c.items[0].id != 1060 || c.items[0].count != 5 {
			t.Fatal("menu", c)
		}
		if s.selected.ClassID == 4 {
			if c.items[1].id != 1835 || c.items[1].count != 100 || c.total != 250 {
				t.Fatal("SS", c)
			}
		} else if c.items[1].id != 2509 || c.items[1].count != 50 || c.total != 150 {
			t.Fatal("SpS", c)
		}
	}
	s := w.members[2]
	s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 1835, 22, 7), peerPiece(s, 1060, 23, 1))
	if c := s.raidMerchant(); c.lines != 1 || c.items[1].count != 93 || c.total != 186 {
		t.Fatal("deficit", c)
	}
	s.bag()[2].Quantity = 10
	if c := s.raidMerchant(); c.lines != 0 {
		t.Fatal("unneeded purchase")
	}
	s.bag()[0].def.bow = true
	s.bag()[0].def.weaponType = "BOW"
	s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 17, 24, 3))
	if c := s.raidMerchant(); c.lines != 1 || c.items[2].id != 17 || c.items[2].count != 47 {
		t.Fatal("arrows", c)
	}
	s.bag()[4].Quantity = 5
	if c := s.raidMerchant(); c.lines != 0 {
		t.Fatal("arrow refill loop")
	}
}

func TestBartzRaidBuyRefusal(t *testing.T) {
	for _, mode := range []string{"off", "qa", "guest", "world", "missing", "wrong merchant", "hidden", "range", "menu", "tax", "reserve", "weight", "slots", "busy", "grade"} {
		t.Run(mode, func(t *testing.T) {
			w, n := raidShopWorld(t)
			s := w.members[0]
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_RAID_BUY", "")
			case "qa":
				w.qa = true
			case "guest":
				s.actor.mapBot = false
			case "world":
				w.g.server.ID = 2
			case "missing":
				w.g.shops = nil
			case "wrong merchant":
				n.data.ID++
			case "hidden":
				for _, m := range w.members {
					delete(m.visible, n.id)
				}
			case "range":
				n.x = spawnX + 161
			case "menu":
				n.data.pages = nil
			case "tax", "reserve":
				for _, m := range w.members {
					m.bag()[1].Quantity = 12149
				}
				if mode == "tax" {
					w.g.tax = map[int32]int32{n.id: 100}
					s.bag()[1].Quantity = 12150
				}
			case "weight":
				d := w.g.defs[1060]
				d.weight = 1000000000
				w.g.defs[1060] = d
			case "slots":
				for _, m := range w.members {
					m.bags[m.actor.id] = append(m.bag(), make(bag, 78)...)
				}
			case "busy":
				w.peerTrade.pending = &peerTransfer{seller: s}
			case "grade":
				for _, m := range w.members {
					m.bag()[0].def.grade = "S"
				}
			}
			before := s.count(57)
			if err := w.bartzRaidBuy(time.Now()); err != nil || s.count(57) != before || s.count(1060) != 0 || s.merchant != 0 {
				t.Fatal("unexpected purchase", err)
			}
		})
	}
}

func TestBartzRaidBuyDown(t *testing.T) {
	w, n := raidShopWorld(t)
	t.Setenv("L2SOLO_BARTZ_RAID_KIT", "")
	t.Setenv("L2SOLO_BARTZ_RAID_PLAN", "1")
	now := time.Now()
	p := w.parties[0]
	b := w.g.mobiles[0].raid
	b.boss.hp = 0
	b.hideUntil(now.Add(15 * time.Second))
	n.data.pages = nil
	if err := w.bartzRaidBuy(now); err != nil || !p.raid.buyCheck.Equal(now.Add(30*time.Second)) {
		t.Fatal("eligible while down", err)
	}
	if err := w.bartzRaidBuy(now.Add(time.Second)); err != nil || !p.raid.buyCheck.Equal(now.Add(30*time.Second)) {
		t.Fatal("repeated buy", err)
	}
}
