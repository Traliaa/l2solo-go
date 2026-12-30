package interlude

import (
	"testing"
	"time"
)

func giranTraveller(t *testing.T) (*worldTrio, *play, *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_GIRAN_TRAVEL", "1")
	w, s, _ := stallWorld(t, 80)
	c := w.g.classes[0]
	levels := bartzPartyWorld().g.classes[4]
	c.curve, c.gains = levels.curve, levels.gains
	w.g.classes[0] = c
	s.selected.Xp = 4100
	s.health = s.base().hp
	s.selected.PosX = 74000
	s.publishPeer()
	gate := &npc{id: 71, point: point{74350, 148600, -3464}, data: &npcData{Type: "Teleporter", ID: 30001, pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_showTeleports NORMAL">Go</a>`}}}
	w.campus.gates[0].point.x = 82300
	w.campus.gates = append(w.campus.gates, gate)
	w.g.gates = map[int32][]destination{30001: {{Name: "Giran", X: 82000, Y: 148600, Z: -3464, Fee: 1000, Item: 57}}}
	return w, s, gate
}

func TestBartzGiranTravelBudget(t *testing.T) {
	w, s, g := giranTraveller(t)
	s.findItem(57).Quantity = 16000
	legs := w.giranRoute(s)
	if len(legs) != 1 || legs[0].gate != g || legs[0].fare(41) != 1000 || legs[0].fare(40) != 0 {
		t.Fatal("route", legs)
	}
	j := giranJourney{legs: legs}
	if !j.canPay(s) {
		t.Fatal("exact fare and reserve")
	}
	s.findItem(57).Quantity--
	if j.canPay(s) || len(w.giranRoute(s)) > 0 {
		t.Fatal("over budget")
	}
	s.selected.Xp = 4000
	if !j.canPay(s) {
		t.Fatal("free through level 40")
	}
	w.g.gates[30001][0].Fee++
	if j.canPay(s) {
		t.Fatal("stale menu")
	}
	w.g.gates[30001][0].Item = 1060
	if len(w.giranRoute(s)) != 0 {
		t.Fatal("non-adena gate")
	}
}

func TestBartzGiranTravelConnections(t *testing.T) {
	w, s, gate := giranTraveller(t)
	mid := &npc{id: 72, point: point{78100, 148600, -3464}, data: &npcData{Type: "Teleporter", ID: 30002, pages: gate.data.pages}}
	w.campus.gates = append(w.campus.gates, mid)
	w.g.gates[30002] = w.g.gates[30001]
	w.g.gates[30001] = []destination{{Name: "transfer", X: 78000, Y: 148600, Z: -3464, Fee: 500}}
	legs := w.giranRoute(s)
	if len(legs) != 2 || legs[0].gate != gate || legs[1].gate != mid {
		t.Fatal("transfer", legs)
	}
	s.findItem(57).Quantity = 16499
	if len(w.giranRoute(s)) != 0 {
		t.Fatal("second leg unaffordable")
	}
	s.findItem(57).Quantity = 50000
	w.g.gates[30001] = append(w.g.gates[30001], w.g.gates[30002][0])
	if path := w.giranRoute(s); len(path) != 1 || path[0].index != 1 {
		t.Fatal("direct link", path)
	}
}

func TestBartzGiranTravelAdmission(t *testing.T) {
	now := time.Now()
	for _, change := range []func(*worldTrio, *play, *npc){
		func(w *worldTrio, s *play, g *npc) { t.Setenv("L2SOLO_BARTZ_GIRAN_TRAVEL", "") },
		func(w *worldTrio, s *play, g *npc) { t.Setenv("L2SOLO_BARTZ_STALLS", "") },
		func(w *worldTrio, s *play, g *npc) { w.g.server.ID = 2 },
		func(w *worldTrio, s *play, g *npc) { s.qaPilot = true },
		func(w *worldTrio, s *play, g *npc) { s.worldBot = false },
		func(w *worldTrio, s *play, g *npc) { s.selected.Xp = 500 },
		func(w *worldTrio, s *play, g *npc) { s.findItem(1060).Quantity = 50 },
		func(w *worldTrio, s *play, g *npc) { w.parties[0].trip = &courseTrip{} },
		func(w *worldTrio, s *play, g *npc) { s.actor.pendingInvite.Store(true) },
		func(w *worldTrio, s *play, g *npc) { w.g.gates[30001][0].Min = 42 },
		func(w *worldTrio, s *play, g *npc) { g.data.pages = nil },
		func(w *worldTrio, s *play, g *npc) { w.g.geo.tiles = nil },
		func(w *worldTrio, s *play, g *npc) { w.parties[0].members = append(w.parties[0].members, s) },
	} {
		w, s, g := giranTraveller(t)
		change(w, s, g)
		if err := w.market(now); err != nil || w.giranTravelBusy(w.parties[0]) || s.store != nil {
			t.Fatalf("invalid departure %p: %v", change, err)
		}
	}
}

func TestBartzGiranTravelApproach(t *testing.T) {
	w, s, _ := giranTraveller(t)
	now := time.Now()
	if err := w.market(now); err != nil || !w.giranTravelBusy(w.parties[0]) || len(w.peerPool(now)) != 0 {
		t.Fatal("travel admission", err, s.base().level, s.health)
	}
	if err := w.market(now.Add(time.Millisecond)); err != nil || len(s.move.path) == 0 {
		t.Fatal("missing gate approach", err)
	}
	s.health = s.base().hp / 2
	if err := w.market(now.Add(time.Second)); err != nil || w.giranTravelBusy(w.parties[0]) || len(s.move.path) != 0 || s.count(57) != 50000 {
		t.Fatal("unsafe walk", err)
	}
	s.health = s.base().hp
	if err := w.market(now.Add(time.Minute)); err != nil || w.giranTravelBusy(w.parties[0]) {
		t.Fatal("cooldown", err)
	}
	if err := w.market(now.Add(3 * time.Minute)); err != nil || !w.giranTravelBusy(w.parties[0]) {
		t.Fatal("retry", err)
	}
	if err := w.market(now.Add(9 * time.Minute)); err != nil || w.giranTravelBusy(w.parties[0]) {
		t.Fatal("trip expiry", err)
	}
}

func TestBartzGiranTravelSquare(t *testing.T) {
	w, s, _ := giranTraveller(t)
	now := time.Now()
	if err := w.market(now); err != nil {
		t.Fatal(err)
	}
	j := w.giranStalls.travel.trips[s]
	if j == nil {
		t.Fatal("no trip")
	}
	landing := j.legs[0].landing()
	other := &play{}
	w.giranStalls.travel.trips[other] = &giranJourney{spot: j.spot}
	next, ok := w.giranSpot(s, landing)
	if !ok || distance3(next, j.spot) < 110 {
		t.Fatal("reserved stall overlap", next, j.spot)
	}
	delete(w.giranStalls.travel.trips, other)
	// The separate PostgreSQL test covers the actual gate transaction.
	// Start at its landing to isolate walking and stall handover here.
	j.legs = nil
	s.selected.PosX = landing.x
	s.publishPeer()
	for i := 1; i < 100 && s.store == nil; i++ {
		if err := w.market(now.Add(time.Duration(i) * 200 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	if s.store == nil || !s.sitting || w.giranTravelBusy(w.parties[0]) || !bartzStallBusy(w.parties[0]) || distance3(position(s.selected), j.spot) > 30 {
		t.Fatal("stall handover", position(s.selected), j.spot, s.store)
	}
	if w.giranStalls.travel.retry[s.actor.id].Before(now.Add(15 * time.Minute)) {
		t.Fatal("immediate repeat journey after opening")
	}
}
