package interlude

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func specialtyWorld(t *testing.T, now time.Time) (*worldTrio, *play, *play) {
	t.Helper()
	w, s, b := demandWorld(t)
	t.Setenv("L2SOLO_BARTZ_SPECIALTY", "1")
	w.g.report.Warsmith = true
	w.g.classes[57] = w.g.classes[0]
	b.selected.ClassID = 57
	b.learned = []skillDefinition{{ID: 172, DisplayLevel: 1}}
	b.mp = 10
	b.botBook = []int32{99}
	r := craftRecipe{ID: 99, Level: 1, Kind: "dwarven", Chance: 100, Scroll: 6201, Materials: []craftItem{{1867, 3}, {1867, 3}}, Output: craftItem{6105, 1}}
	r.Cost.MP = 1
	w.g.recipes = map[int32]craftRecipe{99: r}
	w.campus.ingredients = map[int32]bool{1867: true}
	w.g.defs[1867] = itemDef{slot: -1, stackable: true, price: 100, weight: 1}
	s.bags[s.actor.id] = bag{peerPiece(s, 57, 31, 50000), peerPiece(s, 1867, 32, 16)}
	b.bags[b.actor.id] = bag{peerPiece(b, 57, 33, 50000), peerPiece(b, 1867, 34, 2)}
	s.publishPeer()
	b.publishPeer()
	syncPlayers(t, s, b)
	fills := demandFills(now, "ask")
	for i := range fills {
		fills[i].item = 1867
	}
	h := &w.peerTrade.history
	h.prices, h.demand = giranMarketStats(now, w.g.defs, fills)
	return w, s, b
}

func TestBartzGiranSpecialtyLots(t *testing.T) {
	w, s, _ := demandWorld(t)
	t.Setenv("L2SOLO_BARTZ_SPECIALTY", "1")
	seen := map[giranKind]bool{}
	for i := 0; i < 8; i++ {
		s.user = fmt.Sprintf("w1_starter_%d", i)
		s.actor.owner, s.selected.OwnerName = s.user, s.user
		want := giranSpecialty(s.user)
		seen[want] = true
		var lots []giranLot
		for _, k := range []giranKind{giranEquipment, giranPotion, giranSoul, giranSpirit} {
			lots = append(lots, giranLot{seller: s, v: peerPiece(s, int32(k)+100, 1, 1), product: giranProduct{kind: k}})
		}
		w.rankGiranLots(lots, nil)
		if lots[0].product.kind != want || giranSpecialty(s.user) != want {
			t.Fatal("unstable preference", s.user, want, lots[0].product)
		}
		urgent := lots[3].v.ItemID
		w.rankGiranLots(lots, map[int32]int32{urgent: 900})
		if lots[0].v.ItemID != urgent {
			t.Fatal("ignored acute shortage")
		}
	}
	if len(seen) != 4 {
		t.Fatal("missing categories", seen)
	}
	for _, name := range []string{"SPECIALTY", "DEMAND", "PRICE_HISTORY", "STALLS"} {
		t.Setenv("L2SOLO_BARTZ_"+name, "")
		if w.specialtyEnabled() {
			t.Fatal("requires", name)
		}
		t.Setenv("L2SOLO_BARTZ_"+name, "1")
	}
	w.g.server.ID = 2
	if w.specialtyEnabled() {
		t.Fatal("wrong world")
	}
}

func TestBartzGiranSpecialty(t *testing.T) {
	now := time.Now()
	w, s, b := specialtyWorld(t, now)
	o := w.giranSupplyOffer(now)
	if o.buyer != b || o.seller != s || o.item != 1867 || o.object != 32 || o.qty != 4 || o.price != 90 || !o.giran {
		t.Fatal("material shortfall", o, giranSmith(b), w.peerFree(s, now), w.peerFree(b, now), peerNear(s, b))
	}
	if mode, lines := w.stallList(s, now); mode != 0 || len(lines) != 0 {
		t.Fatal("private ingredient exposed", lines)
	}
	w.campus.vendors = []vendorItem{{offer: offer{id: 1867, price: 82}}}
	if got := w.giranSupplyOffer(now); got.price != 82 {
		t.Fatal("NPC price", got)
	}
	w.campus.vendors[0].price = 73
	if got := w.giranSupplyOffer(now); got.buyer != nil {
		t.Fatal("floor", got)
	}
	w.campus.vendors = nil
	w.peerTrade.bought = map[[2]int32]time.Time{{b.actor.id, 1867}: now.Add(time.Minute)}
	if w.giranSupplyOffer(now).buyer != nil || w.giranSupplyOffer(now.Add(time.Minute)).buyer != b {
		t.Fatal("repeat purchase")
	}
	w.peerTrade.bought = map[[2]int32]time.Time{{s.actor.id, 1867}: now.Add(time.Minute)}
	if w.giranSupplyOffer(now).buyer != nil {
		t.Fatal("round trip")
	}
	w.peerTrade.bought = nil
	b.findItem(1867).Quantity = 6
	w.giranSupplyPulse(now)
	if w.peerTrade.pending != nil || !w.peerTrade.specialty.next.After(now) {
		t.Fatal("unneeded purchase or retry storm")
	}
}

func TestBartzGiranSpecialtyReject(t *testing.T) {
	now := time.Now()
	for name, change := range map[string]func(*worldTrio, *play, *play){
		"player":         func(_ *worldTrio, s, b *play) { s.actor.mapBot = false },
		"qa":             func(_ *worldTrio, s, b *play) { b.qaPilot = true },
		"self":           func(_ *worldTrio, s, b *play) { s.user = b.user },
		"far":            func(_ *worldTrio, s, b *play) { s.selected.PosX -= 71 },
		"unknown":        func(_ *worldTrio, s, b *play) { b.peers = nil },
		"no skill":       func(_ *worldTrio, s, b *play) { b.learned = nil },
		"no MP":          func(_ *worldTrio, s, b *play) { b.mp = 0 },
		"wrong class":    func(_ *worldTrio, s, b *play) { b.selected.ClassID = 0 },
		"no recipe":      func(_ *worldTrio, s, b *play) { b.botBook = nil },
		"no pressure":    func(w *worldTrio, s, b *play) { w.peerTrade.history.demand = nil },
		"no price":       func(w *worldTrio, s, b *play) { w.peerTrade.history.prices = nil },
		"reserved":       func(_ *worldTrio, s, b *play) { s.findItem(1867).Quantity = 13 },
		"owner":          func(_ *worldTrio, s, b *play) { s.findItem(1867).CharacterID = b.actor.id },
		"funds":          func(_ *worldTrio, s, b *play) { b.findItem(57).Quantity = 6079 },
		"overflow":       func(_ *worldTrio, s, b *play) { s.findItem(57).Quantity = math.MaxInt32 - 359 },
		"heavy":          func(w *worldTrio, s, b *play) { d := w.g.defs[1867]; d.weight = 2100; w.g.defs[1867] = d },
		"quest":          func(w *worldTrio, s, b *play) { d := w.g.defs[1867]; d.category = 3; w.g.defs[1867] = d },
		"not material":   func(w *worldTrio, s, b *play) { w.campus.ingredients = nil },
		"oversized":      func(w *worldTrio, s, b *play) { w.g.recipes[99].Materials[0].Count = 31 },
		"other shortage": func(w *worldTrio, s, b *play) { w.g.recipes[99].Materials[0].ID = 1868 },
		"output held":    func(_ *worldTrio, s, b *play) { b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 6105, 56, 1)) },
		"traveller":      func(w *worldTrio, s, b *play) { w.giranStalls.travel.trips = map[*play]*giranJourney{s: {}} },
		"store":          func(_ *worldTrio, s, b *play) { s.store = &privateStore{} },
	} {
		t.Run(name, func(t *testing.T) {
			w, s, b := specialtyWorld(t, now)
			change(w, s, b)
			if o := w.giranSupplyOffer(now); o.buyer != nil {
				t.Fatal("unexpected offer", o)
			}
		})
	}
}
