package interlude

import (
	"context"
	"testing"
	"time"
)

func giranBenchmarks(now time.Time, defs itemDefs, fills []giranFill) map[int32]int32 {
	prices, _ := giranMarketStats(now, defs, fills)
	return prices
}

func TestBartzGiranHistory(t *testing.T) {
	now := time.Now()
	defs := itemDefs{6105: {price: 20000}}
	fills := []giranFill{
		{1, 6105, 19000, 1, 95, now, "ask"},
		{2, 6105, 19000, 1, 95, now, "ask"},
		{3, 6105, 19000, 1, 95, now, "ask"},
		{1, 6105, 17000, 100, 85, now.Add(-time.Hour), "ask"},
		{4, 6105, 15000, 1000, 75, now, "ask"},
		{5, 6105, 18000, 1, 95, now, "ask"},
		{6, 6105, 18000, 1, 90, now.Add(-73 * time.Hour), "ask"},
		{7, 6105, 18000, 1, 90, now.Add(time.Hour), "ask"},
	}
	if got := giranBenchmarks(now, defs, fills)[6105]; got != 19000 {
		t.Fatal("outlier, false rate, stale or duplicate vote", got)
	}
	if got := giranBenchmarks(now, defs, fills[:2])[6105]; got != 0 {
		t.Fatal("two owners", got)
	}
	fills[2].actor = 1
	if got := giranBenchmarks(now, defs, fills[:3])[6105]; got != 0 {
		t.Fatal("duplicate account", got)
	}
	fills[2] = giranFill{3, 6105, 18000, 30, 90, now, "ask"}
	large := giranBenchmarks(now, defs, fills[:3])[6105]
	fills[2].units = 1
	small := giranBenchmarks(now, defs, fills[:3])[6105]
	fills[2].at = now.Add(-24 * time.Hour)
	old := giranBenchmarks(now, defs, fills[:3])[6105]
	if large >= small || small >= old || old >= 19000 {
		t.Fatal("volume/age weighting", large, small, old)
	}
}

func resaleWorld(t *testing.T) (*worldTrio, *play, *play) {
	t.Helper()
	template, traveller, _ := giranTraveller(t)
	w, s, b := giranWorld(t)
	t.Setenv("L2SOLO_BARTZ_PRICE_HISTORY", "1")
	t.Setenv("L2SOLO_BARTZ_RESALE", "1")
	t.Setenv("L2SOLO_BARTZ_GIRAN", "")
	w.campus.gates = template.campus.gates
	w.g.gates = template.g.gates
	w.g.classes[0] = template.g.classes[0]
	helmet := w.g.defs[6105]
	helmet.price = 20000
	w.g.defs[6105] = helmet
	for i, p := range w.members {
		p.selected.PosX = traveller.selected.PosX + int32(i)*80
		p.selected.Xp = traveller.selected.Xp
		p.health = p.base().hp
		p.bags[p.actor.id] = bag{peerPiece(p, 57, 25+int32(i), 100000)}
		p.publishPeer()
	}
	s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 6105, 31, 1), peerPiece(s, 6105, 32, 1))
	syncPlayers(t, w.members...)
	w.peerTrade.history.prices = map[int32]int32{6105: 19000}
	return w, s, b
}

func TestBartzGiranResale(t *testing.T) {
	w, s, b := resaleWorld(t)
	now := time.Now()
	o, j := w.resaleOffer(now)
	if j == nil || o.buyer != b || o.seller != s || o.price != 16000 || o.gain != 2000 || o.object != 32 || j.cargo.price != 19000 {
		t.Fatal("profitable spare", o, j)
	}
	receipt := peerReceipt{buyer: bag{peerPiece(b, 57, 26, 84000), peerPiece(b, 6105, 55, 1)}, seller: bag{peerPiece(s, 57, 25, 116000), peerPiece(s, 6105, 31, 1)}, paid: true, product: 6105}
	done := make(chan peerReceipt, 1)
	w.peerTrade.pending = &peerTransfer{seller: s, buyer: b, resale: j, done: done, cancel: func() {}}
	done <- receipt
	if err := w.pollPeer(now); err != nil || !w.giranTravelBusy(j.party) || j.cargo.object != 55 {
		t.Fatal("accepted cargo", err, j)
	}
	if _, lines := w.stallList(b, now); len(lines) != 0 {
		t.Fatal("ordinary duplicate restriction bypassed")
	}
	if _, lines := w.giranCargo(b, j, now); len(lines) != 1 || lines[0].price != 19000 {
		t.Fatal("missing paid lot")
	}
	b.findItem(6105).ObjectID++
	if _, lines := w.giranCargo(b, j, now); len(lines) != 0 {
		t.Fatal("object substitution")
	}
	if err := w.bartzGiranTravel(now.Add(6 * time.Minute)); err != nil || w.giranTravelBusy(j.party) || b.count(6105) != 1 || b.count(57) != 84000 {
		t.Fatal("timeout", err)
	}
}

func TestBartzGiranResaleGuards(t *testing.T) {
	now := time.Now()
	w, s, b := resaleWorld(t)
	for _, bad := range []func() func(){
		func() func() { s.qaPilot = true; return func() { s.qaPilot = false } },
		func() func() { b.worldBot = false; return func() { b.worldBot = true } },
		func() func() { b.selected.PosX += 100; return func() { b.selected.PosX -= 100 } },
		func() func() { b.findItem(57).Quantity = 68000; return func() { b.findItem(57).Quantity = 100000 } },
		func() func() { w.g.gates[30001][0].Fee = 1800; return func() { w.g.gates[30001][0].Fee = 1000 } },
		func() func() {
			w.peerTrade.broker.quiet = map[int32]time.Time{6105: now.Add(time.Minute)}
			return func() { w.peerTrade.broker.quiet = nil }
		},
		func() func() {
			w.campus.vendors = []vendorItem{{offer: offer{id: 6105, price: 17000}}}
			return func() { w.campus.vendors = nil }
		},
		func() func() { s.bags[s.actor.id] = s.bag()[:2]; return func() { s.bags[s.actor.id] = s.bag()[:3] } },
	} {
		restore := bad()
		if _, j := w.resaleOffer(now); j != nil {
			t.Fatalf("invalid trade %p", bad)
		}
		restore()
	}
	if resaleMargin(16000, 19000, 1720) != 1280 || resaleMargin(16000, 19000, 1721) != 0 || resaleMargin(100, 124, 0) != 0 {
		t.Fatal("minimum net margin")
	}
	for _, flag := range []string{"PRICE_HISTORY", "RESALE", "GIRAN_TRAVEL", "STALLS"} {
		t.Setenv("L2SOLO_BARTZ_"+flag, "")
		if w.resaleEnabled() {
			t.Fatal(flag)
		}
		t.Setenv("L2SOLO_BARTZ_"+flag, "1")
	}
	w.g.server.ID = 2
	if w.resaleEnabled() || w.priceHistoryEnabled() {
		t.Fatal("other world")
	}
}

func TestBartzGiranHistoryCache(t *testing.T) {
	w, s, _ := resaleWorld(t)
	now := time.Now()
	h := &w.peerTrade.history
	_, cancel := context.WithCancel(t.Context())
	*h = giranHistory{loading: make(chan []giranFill, 1), cancel: cancel}
	if err := w.market(now); err != nil || len(w.giranStalls.travel.trips) != 0 {
		t.Fatal("ordinary travel raced first survey", err)
	}
	h.loading <- []giranFill{{1, 6105, 19000, 1, 95, now, "ask"}, {2, 6105, 19000, 1, 95, now, "ask"}, {3, 6105, 19000, 1, 95, now, "ask"}}
	w.giranPricePulse(now)
	if _, lines := w.stallList(s, now); len(lines) != 1 || lines[0].price != 19000 || !h.next.After(now) {
		t.Fatal("fresh cache", lines)
	}
	t.Setenv("L2SOLO_BARTZ_PRICE_HISTORY", "")
	w.giranPricePulse(now)
	if _, lines := w.stallList(s, now); len(lines) != 1 || lines[0].price != 18000 {
		t.Fatal("default price", lines)
	}
}

func TestBartzGiranResaleFare(t *testing.T) {
	w, _, b := resaleWorld(t)
	mid := &npc{id: 72, point: point{78100, 148600, -3464}, data: &npcData{Type: "Teleporter", ID: 30002, pages: w.campus.gates[1].data.pages}}
	w.campus.gates = append(w.campus.gates, mid)
	w.g.gates[30002] = []destination{w.g.gates[30001][0]}
	w.g.gates[30001][0].Fee = 4000
	w.g.gates[30001] = append(w.g.gates[30001], destination{Name: "transfer", X: 78000, Y: 148600, Z: -3464, Fee: 500})
	o, j := w.resaleOffer(time.Now())
	if len(w.giranRoute(b)) != 1 || j == nil || len(j.legs) != 2 || o.gain != 1500 {
		t.Fatal("cheaper transfer", o, j)
	}
}
