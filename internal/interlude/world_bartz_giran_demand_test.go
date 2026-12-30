package interlude

import (
	"math"
	"testing"
	"time"
)

func demandFills(at time.Time, kind string) []giranFill {
	return []giranFill{{1, 1060, 90, 10, 90, at, kind}, {2, 1060, 90, 10, 90, at, kind}, {3, 1060, 90, 10, 90, at, kind}}
}

func TestBartzGiranDemandBook(t *testing.T) {
	now := time.Now()
	defs := itemDefs{1060: {price: 100}}
	fills := demandFills(now, "ask")
	fills[2].kind = "bid"
	fills = append(fills, giranFill{2, 1060, 90, 100000, 90, now.Add(-time.Minute), "bid"},
		giranFill{4, 1060, 75, 10, 75, now, "bid"}, giranFill{5, 1060, 90, 10, 90, now, "rate"},
		giranFill{6, 1060, 90, 10, 90, now, "craft"}, giranFill{7, 1060, 90, 10, 90, now.Add(-73 * time.Hour), "ask"})
	_, stats := giranMarketStats(now, defs, fills)
	d := stats[1060]
	if d.asks.units != 20 || d.bids.units != 10 || d.asks.adena != 1800 || d.bids.adena != 900 ||
		d.pressure(giranFlow{}) <= 0 || d.pressure(giranFlow{owners: 2, volume: 20}) >= 0 {
		t.Fatal(d)
	}
	_, old := giranMarketStats(now.Add(48*time.Hour), defs, fills)
	if old[1060].pressure(giranFlow{}) >= d.pressure(giranFlow{}) {
		t.Fatal("old fills retained full weight")
	}
	_, sparse := giranMarketStats(now, defs, fills[1:])
	if len(sparse) != 0 {
		t.Fatal("median outlier or alternate kind passed", sparse)
	}
	fills = demandFills(now, "ask")
	for i := range fills {
		fills[i].price, fills[i].units = 45000, 100000
	}
	defs[1060] = itemDef{price: 50000}
	_, large := giranMarketStats(now, defs, fills)
	if large[1060].asks.adena != 13500000000 || large[1060].asks.volume != 90 {
		t.Fatal("turnover overflow or uncapped influence", large)
	}
}

func demandWorld(t *testing.T) (*worldTrio, *play, *play) {
	t.Helper()
	w, s, b := competitionWorld(t, 80)
	t.Setenv("L2SOLO_BARTZ_COMPETITION", "")
	t.Setenv("L2SOLO_BARTZ_DEMAND", "1")
	t.Setenv("L2SOLO_BARTZ_PRICE_HISTORY", "1")
	return w, s, b
}

func TestBartzGiranDemandMenus(t *testing.T) {
	w, s, b := demandWorld(t)
	now := time.Now()
	w.members, w.parties = w.members[:1], w.parties[:1]
	h := &w.peerTrade.history
	pulse := func(seconds int) {
		t.Helper()
		if err := w.market(now.Add(time.Duration(seconds) * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	h.loading, h.cancel = make(chan []giranFill, 1), func() {}
	pulse(0)
	if s.store != nil {
		t.Fatal("opened before first survey")
	}
	asks := demandFills(now, "ask")
	h.loading <- asks
	pulse(0)
	before := s.store
	if before == nil || before.lines[0].price != 95 || before.lines[0].qty != 10 {
		t.Fatal("scarce stock", before)
	}
	h.loading, h.cancel = make(chan []giranFill, 1), func() {}
	h.loading <- append(asks, demandFills(now.Add(time.Second), "bid")...)
	pulse(61)
	pulse(89)
	if before != s.store {
		t.Fatal("early price change")
	}
	w.peerTrade.pending = &peerTransfer{seller: s}
	if err := w.bartzStalls(now.Add(90 * time.Second)); err != nil || s.store != before {
		t.Fatal("in flight", err)
	}
	w.peerTrade.pending = nil
	pulse(91)
	if before == s.store || before.lines[0].price != 95 || s.store.lines[0].price != 85 ||
		s.store.lines[0].qty != 10 || s.store.requests != before.requests || b.nearPrivate(s.actor, before) || !b.nearPrivate(s.actor, s.store) {
		t.Fatal("stale quote or incorrect remainder", before, s.store)
	}
	second := s.store
	pulse(182)
	if s.store != second {
		t.Fatal("cumulative adjustment")
	}
}

func TestBartzGiranDemandRanking(t *testing.T) {
	w, s, _ := demandWorld(t)
	now := time.Now()
	s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 6105, 51, 1), peerPiece(s, 6105, 52, 1))
	h := &w.peerTrade.history
	if _, lines := w.stallList(s, now); len(lines) != 2 || lines[0].item != 6105 || lines[1].price != 90 {
		t.Fatal("default order", lines)
	}
	h.prices, h.demand = giranMarketStats(now, w.g.defs, demandFills(now, "ask"))
	w.campus.vendors = []vendorItem{{offer: offer{id: 1060, price: 92}}}
	s.findItem(1060).Quantity = 53
	if _, lines := w.stallList(s, now); len(lines) != 2 || lines[0].item != 1060 || lines[0].qty != 3 || lines[0].price != 92 {
		t.Fatal("ranking, reserve, NPC cap", lines)
	}
	s.findItem(1060).Quantity = 50
	if _, lines := w.stallList(s, now); len(lines) != 1 || lines[0].item != 6105 {
		t.Fatal("protected reserve", lines)
	}
	s.findItem(1060).Quantity = 53
	s.findItem(57).Quantity = math.MaxInt32 - 275
	if _, lines := w.stallList(s, now); len(lines) != 0 {
		t.Fatal("wallet overflow", lines)
	}
	for _, name := range []string{"DEMAND", "STALLS", "PRICE_HISTORY"} {
		t.Setenv("L2SOLO_BARTZ_"+name, "")
		if w.giranDemandEnabled() {
			t.Fatal(name)
		}
		t.Setenv("L2SOLO_BARTZ_"+name, "1")
	}
	w.g.server.ID = 2
	if w.giranDemandEnabled() {
		t.Fatal("outside world one")
	}
}

func TestBartzGiranDemandCompetition(t *testing.T) {
	w, s, b := demandWorld(t)
	now := time.Now()
	t.Setenv("L2SOLO_BARTZ_COMPETITION", "1")
	h := &w.peerTrade.history
	h.prices, h.demand = giranMarketStats(now, w.g.defs, demandFills(now, "ask"))
	if err := w.market(now); err != nil || s.store == nil {
		t.Fatal(err)
	}
	if w.giranPressure(b, now)[1060] >= w.giranPressure(s, now)[1060] {
		t.Fatal("live inventory missing")
	}
	if err := w.market(now.Add(4 * time.Second)); err != nil || b.store == nil || b.store.lines[0].price != 94 {
		t.Fatal("undercut", err, b.store)
	}
	if err := w.market(now.Add(91 * time.Second)); err != nil || s.store.lines[0].price != 93 {
		t.Fatal("competition refresh", err, s.store)
	}
}
