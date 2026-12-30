package interlude

import (
	"testing"
	"time"
)

func competitionWorld(t *testing.T, stock int32) (*worldTrio, *play, *play) {
	t.Helper()
	w, s, b := giranWorld(t)
	t.Setenv("L2SOLO_BARTZ_STALLS", "1")
	t.Setenv("L2SOLO_BARTZ_COMPETITION", "1")
	t.Setenv("L2SOLO_BARTZ_GIRAN", "")
	t.Setenv("L2SOLO_BARTZ_GIRAN_TRAVEL", "")
	w.campus.gates[0].x += 300
	w.g.defs[1060] = itemDef{slot: -1, stackable: true, price: 100, weight: 1, potion: &potionEffect{Power: 2}}
	for i, p := range w.members {
		p.bags[p.actor.id] = bag{peerPiece(p, 1060, 25+int32(i), stock), peerPiece(p, 57, 35+int32(i), 50000)}
		p.actor.goods = nil
		p.publishPeer()
	}
	syncPlayers(t, w.members...)
	return w, s, b
}

func TestBartzGiranCompetition(t *testing.T) {
	for _, tt := range []struct {
		stock, initial, opening, refreshed int32
	}{{80, 90, 89, 88}, {3, 80, 81, 82}} {
		w, a, b := competitionWorld(t, tt.stock)
		now := time.Now()
		pulse := func(seconds int) {
			t.Helper()
			if err := w.market(now.Add(time.Duration(seconds) * time.Second)); err != nil {
				t.Fatal(err)
			}
		}
		pulse(0)
		old := a.store
		if old == nil || old.lines[0].price != tt.initial {
			t.Fatal("first stall", old)
		}
		pulse(4)
		if b.store == nil || b.store.lines[0].price != tt.opening {
			t.Fatal("rival opening price", b.store)
		}
		pulse(89)
		if a.store != old {
			t.Fatal("changed inside quiet period")
		}
		w.peerTrade.pending = &peerTransfer{seller: a}
		if err := w.bartzStalls(now.Add(90 * time.Second)); err != nil || a.store != old {
			t.Fatal("changed while settling", err)
		}
		w.peerTrade.pending = nil
		pulse(91)
		if a.store == old || a.store.lines[0].price != tt.refreshed || old.lines[0].price != tt.initial ||
			a.store.requests != old.requests || b.nearPrivate(a.actor, old) || !b.nearPrivate(a.actor, a.store) {
			t.Fatal("immutable store replacement", old, a.store)
		}
		remaining := b.store.lines[0]
		remaining.qty -= 4
		if err := b.privateRemainder([]goodsLine{remaining}); err != nil {
			t.Fatal(err)
		}
		pulse(95)
		if b.store.lines[0] != remaining {
			t.Fatal("fill did not reset delay")
		}
		pulse(185)
		pulse(186)
		if b.store.lines[0].qty != remaining.qty || b.store.lines[0].price == remaining.price {
			t.Fatal("repricing did not preserve partial volume", b.store)
		}
		pulse(310)
		if len(w.giranStalls.quotes) != 0 {
			t.Fatal("expired quotes retained")
		}
	}
}

func TestBartzGiranCompetitionLimits(t *testing.T) {
	ask, bid := goodsLine{price: 90, qty: 10}, goodsLine{price: 80, qty: 10}
	if giranCompete(1, ask, 90, 1, 100, 100, 0) != 85 ||
		giranCompete(1, ask, 90, 91, 100, 100, 0) != 90 ||
		giranCompete(1, goodsLine{price: 74, qty: 1}, 74, 1, 100, 74, 0) != 74 ||
		giranCompete(3, bid, 80, 100, 100, 100, 5000) != 85 ||
		giranCompete(3, bid, 80, 100, 100, 83, 5000) != 83 ||
		giranCompete(3, bid, 80, 100, 100, 100, 829) != 82 ||
		giranCompete(3, bid, 80, 100, 100, 100, 809) != 80 {
		t.Fatal("concession, NPC, floor or available cash")
	}
}

func TestBartzGiranCompetitionScope(t *testing.T) {
	w, a, b := competitionWorld(t, 80)
	now := time.Now()
	if err := w.market(now); err != nil || a.store == nil {
		t.Fatal(err)
	}
	if len(w.giranRivals(a, 1, now)) != 0 || len(w.giranRivals(b, 3, now)) != 0 || len(w.giranRivals(b, 1, now.Add(5*time.Minute))) != 0 {
		t.Fatal("self, opposite side or expired quote")
	}
	line := goodsLine{item: 1060, enchant: 1, qty: 1, price: 90}
	if w.competingLines(b, 1, []goodsLine{line}, []goodsLine{line}, now)[0] != line {
		t.Fatal("unlike enchantments")
	}
	a.qaPilot = true
	if len(w.giranRivals(b, 1, now)) != 0 {
		t.Fatal("QA stall")
	}
	a.qaPilot = false
	b.selected.PosX += 1600
	if len(w.giranRivals(b, 1, now)) != 0 {
		t.Fatal("out of range")
	}
	b.selected.PosX -= 1600
	w.g.server.ID = 2
	if w.giranCompetition() {
		t.Fatal("other world")
	}
	w.g.server.ID = 1
	t.Setenv("L2SOLO_BARTZ_COMPETITION", "")
	if err := w.market(now.Add(4 * time.Second)); err != nil || b.store == nil || b.store.lines[0].price != 90 {
		t.Fatal("default mode", err, b.store)
	}
}
