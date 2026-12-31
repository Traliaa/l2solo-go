package interlude

import (
	"testing"
	"time"
)

func TestBartzMarketTripReservation(t *testing.T) {
	now := time.Now()
	w, s, _ := giranTraveller(t)
	t.Setenv("L2SOLO_BARTZ_MARKET_TRIP", "")
	if err := w.market(now); err != nil || w.giranStalls.travel.trips[s].booking != nil {
		t.Fatal("disabled", err)
	}
	t.Setenv("L2SOLO_BARTZ_MARKET_TRIP", "1")
	w, s, _ = giranTraveller(t)
	if err := w.market(now); err != nil {
		t.Fatal(err)
	}
	j := w.giranStalls.travel.trips[s]
	if j == nil || j.booking == nil || j.booking.owner != s.actor || len(j.booking.rows) != 1 || j.booking.rows[0].object != 25 {
		t.Fatal("reservation", j)
	}
	row := j.booking.rows[0]
	for _, mutate := range []func(*goodsLine){func(l *goodsLine) { l.qty-- }, func(l *goodsLine) { l.price++ }, func(l *goodsLine) { l.object++ }, func(l *goodsLine) { l.item++ }, func(l *goodsLine) { l.enchant++ }} {
		other := row
		mutate(&other)
		if j.reservedLots([]goodsLine{other}) {
			t.Fatal("substitute", other)
		}
	}
	if !j.reservedLots([]goodsLine{{item: 300}, row}) {
		t.Fatal("order changed")
	}
	landing := j.legs[0].landing()
	j.legs = nil
	s.selected.PosX = landing.x
	s.publishPeer()
	for i := 1; i < 100 && s.store == nil; i++ {
		if err := w.market(now.Add(time.Duration(i) * 200 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	if s.store == nil || s.store.lines[0] != row || w.giranTravelBusy(j.party) {
		t.Fatal("handover", s.store)
	}
}

func TestBartzMarketTripConflict(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_MARKET_TRIP", "1")
	now := time.Now()
	for name, change := range map[string]func(*worldTrio, *play, *npc){
		"offense": func(w *worldTrio, s *play, g *npc) { s.actor.offenseUntil.Store(now.Add(time.Second).UnixNano()) },
		"wounded": func(w *worldTrio, s *play, g *npc) { s.woundedUntil = now.Add(time.Second) },
		"shop":    func(w *worldTrio, s *play, g *npc) { s.managing = true },
		"deal":    func(w *worldTrio, s *play, g *npc) { s.actor.deal = &tradeEnd{peer: &participant{}} },
		"stock":   func(w *worldTrio, s *play, g *npc) { s.findItem(1060).ObjectID++ },
		"fare":    func(w *worldTrio, s *play, g *npc) { w.g.gates[30001][0].Fee++ },
		"gate":    func(w *worldTrio, s *play, g *npc) { g.destroyed.Store(true) },
		"menu":    func(w *worldTrio, s *play, g *npc) { g.data.pages = nil },
		"funds":   func(w *worldTrio, s *play, g *npc) { s.findItem(57).Quantity = 15999 },
	} {
		t.Run(name, func(t *testing.T) {
			w, s, g := giranTraveller(t)
			if err := w.market(now); err != nil || !w.giranTravelBusy(w.parties[0]) {
				t.Fatal("departure", err)
			}
			change(w, s, g)
			cash := s.count(57)
			if err := w.market(now.Add(time.Millisecond)); err != nil || w.giranTravelBusy(w.parties[0]) || s.count(57) != cash || s.store != nil {
				t.Fatal("unsafe transfer", err)
			}
		})
	}
}

func TestBartzMarketTripBid(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_MARKET_TRIP", "1")
	w, s, _ := giranTraveller(t)
	s.findItem(1060).Quantity = 3
	s.findItem(57).Quantity = 16080
	now := time.Now()
	if err := w.market(now); err != nil {
		t.Fatal(err)
	}
	j := w.giranStalls.travel.trips[s]
	if j == nil || j.mode != 3 || j.booking.sample != 25 || !w.marketTripReady(s, j, now) {
		t.Fatal("exact bid budget", j)
	}
	s.findItem(57).Quantity--
	if w.marketTripReady(s, j, now) {
		t.Fatal("fare consumes purchase funds")
	}
	s.selected.Xp = 4000
	if !w.marketTripReady(s, j, now) {
		t.Fatal("free fare")
	}
	s.activeSlot = 1
	if w.marketTripReady(s, j, now) {
		t.Fatal("charged subclass")
	}
	s.findItem(57).Quantity = 50000
	s.findItem(1060).ObjectID++
	if w.marketTripReady(s, j, now) {
		t.Fatal("sample substitution")
	}
}

func testBartzMarketTripStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_GIRAN_TRAVEL", "1")
	t.Setenv("TEST_TRIO_TRANSFER", "1")
	t.Setenv("TEST_TRIO_FREE_GATE", "")
	t.Setenv("L2SOLO_BARTZ_MARKET_TRIP", "1")
	testBartzPeerStorage(t, g)
}

// Only the disposable cluster fixture calls this hook. Change the
// committed inventory after booking and check both refusals before
// returning to the real two-gate journey and its fare assertions.
func testMarketTripRefusals(t *testing.T, w *worldTrio, now time.Time) time.Time {
	t.Helper()
	s := w.members[0]
	start := position(s.selected)
	set := func(id, n int32) {
		t.Helper()
		if _, err := w.g.db.ExecContext(t.Context(), "UPDATE interlude_items SET quantity=$1 WHERE character_id=$2 AND item_id=$3", n, s.actor.id, id); err != nil {
			t.Fatal(err)
		}
		if err := s.loadBags(t.Context()); err != nil || s.count(id) != n {
			t.Fatal(err, id, n)
		}
	}
	for _, tc := range [][3]int32{{1060, 9, 80}, {57, 16599, 50000}} {
		if err := w.market(now); err != nil {
			t.Fatal(err)
		}
		j := w.giranStalls.travel.trips[s]
		if j == nil || j.booking == nil || len(j.legs) != 2 {
			t.Fatal("missing reservation", j)
		}
		set(tc[0], tc[1])
		cash := s.count(57)
		now = now.Add(time.Millisecond)
		if err := w.market(now); err != nil || w.giranTravelBusy(j.party) || s.store != nil || position(s.selected) != start {
			t.Fatal("invalid booking advanced", err)
		}
		if err := s.loadBags(t.Context()); err != nil || s.count(57) != cash {
			t.Fatal("charged refused trip", err)
		}
		set(tc[0], tc[2])
		if err := w.market(now.Add(time.Minute)); err != nil || w.giranTravelBusy(j.party) {
			t.Fatal("early retry", err)
		}
		now = now.Add(3 * time.Minute)
	}
	t.Log("insufficient cargo and second-leg reserve each cancelled before payment")
	return now
}
