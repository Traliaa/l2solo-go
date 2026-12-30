package interlude

import (
	"context"
	"testing"
	"time"
)

func stallWorld(t *testing.T, stock int32) (*worldTrio, *play, *play) {
	t.Helper()
	w, s, b := giranWorld(t)
	t.Setenv("L2SOLO_BARTZ_STALLS", "1")
	t.Setenv("L2SOLO_BARTZ_GIRAN", "")
	w.members = w.members[:1]
	w.parties = w.parties[:1]
	w.g.defs[1060] = itemDef{slot: -1, stackable: true, price: 10, weight: 1, potion: &potionEffect{Power: 2}}
	s.bags[s.actor.id] = bag{peerPiece(s, 1060, 25, stock), peerPiece(s, 57, 26, 50000)}
	s.actor.goods = nil
	b.actor.mapBot, b.worldBot = false, false
	s.publishPeer()
	b.publishPeer()
	syncPlayers(t, b, s)
	return w, s, b
}

func TestBartzGiranStallSale(t *testing.T) {
	w, s, b := stallWorld(t, 80)
	now := time.Now()
	if err := w.market(now); err != nil {
		t.Fatal(err)
	}
	v := s.store
	if v == nil || v.requests == nil || !s.sitting || v.mode != 1 || v.title == "" || len(v.lines) != 1 || v.lines[0].price != 9 || v.lines[0].qty != 10 {
		t.Fatal("opening sell menu", v, s.shopSite(), s.shopIdle(), s.actor.roster() != nil)
	}
	if !bartzStallBusy(w.parties[0]) || w.peerFree(s, now) || s.actor.view.Load().store != v || b.nearTrader(s.actor) {
		t.Fatal("private store changed direct trade or allowed hunting")
	}
	syncPlayers(t, b)
	b.target = s.actor.id
	if err := b.selectPeer(b.peers[s.actor.id]); err != nil || b.viewedStore != v {
		t.Fatal("view", err)
	}
	// Use a wrong unit price to test the complete network handoff without SQL.
	done := make(chan error, 1)
	go func() { done <- b.process(b.ctx, packet{0x79}.ints(s.actor.id, 1, 25, 4, 8)) }()
	select {
	case r := <-v.requests:
		w.acceptStallOrder(s, r)
	case <-time.After(time.Second):
		t.Fatal("no request")
	}
	if err := <-done; err != nil || w.peerTrade.pending != nil || b.viewedStore != nil || s.store != v {
		t.Fatal("rejected quote", err)
	}
	r := goodsRequest{snapshot: b.goodsSnapshot(), quote: v, order: []goodsLine{{object: 25, qty: 4, price: 9}}}
	own, pay, left, ok := s.privateOrder(r)
	if !ok || own[0].qty != 4 || pay[0].qty != 36 || len(left) != 1 || left[0].qty != 6 {
		t.Fatal("partial quote")
	}
	if err := s.privateRemainder(left); err != nil || s.store == v || s.store.requests != v.requests || b.nearPrivate(s.actor, v) {
		t.Fatal("stale quote survived", err)
	}
	if _, _, _, ok := s.privateOrder(r); ok {
		t.Fatal("duplicate payment")
	}
	if err := w.market(now.Add(5 * time.Minute)); err != nil || s.store != nil || s.sitting || bartzStallBusy(w.parties[0]) {
		t.Fatal("timeout", err)
	}
	if err := w.market(now.Add(5*time.Minute + 30*time.Second)); err != nil || s.store != nil {
		t.Fatal("cooldown", err)
	}
	if err := w.market(now.Add(6 * time.Minute)); err != nil || s.store == nil || s.store.requests == v.requests {
		t.Fatal("new listing", err)
	}
}

func TestBartzGiranStallBuy(t *testing.T) {
	w, s, b := stallWorld(t, 3)
	now := time.Now()
	if err := w.market(now); err != nil || s.store == nil || s.store.mode != 3 || s.store.lines[0].price != 8 || s.store.lines[0].qty != 10 {
		t.Fatal("buy order", s.store, err)
	}
	b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 1060, 64, 10))
	r := goodsRequest{snapshot: b.goodsSnapshot(), quote: s.store, order: []goodsLine{{object: 64, item: 1060, qty: 10, price: 8}}}
	own, goods, left, ok := s.privateOrder(r)
	if !ok || own[0].item != 57 || own[0].qty != 80 || goods[0].qty != 10 || len(left) != 0 {
		t.Fatal("buy sides")
	}
	if err := s.privateRemainder(left); err != nil || s.store != nil || s.sitting {
		t.Fatal("sold out", err)
	}
	s.bag()[1].Quantity = 5001
	if _, lines := w.stallList(s, now); len(lines) != 0 {
		t.Fatal("reserve")
	}
}

func TestBartzGiranStallGuards(t *testing.T) {
	now := time.Now()
	for _, change := range []func(*worldTrio, *play, *play){
		func(w *worldTrio, s, b *play) { s.qaPilot = true },
		func(w *worldTrio, s, b *play) { w.g.server.ID = 2 },
		func(w *worldTrio, s, b *play) { s.worldBot = false },
		func(w *worldTrio, s, b *play) { w.g.geo = nil },
		func(w *worldTrio, s, b *play) { s.selected.PosZ += 100 },
		func(w *worldTrio, s, b *play) { s.bag()[0].def.noTrade = true },
		func(w *worldTrio, s, b *play) { w.parties[0].trip = &courseTrip{} },
		func(w *worldTrio, s, b *play) { s.visible = map[int32]*npc{1: {point: position(s.selected)}} },
		func(w *worldTrio, s, b *play) { b.selected.PosX = s.selected.PosX + 45; b.publishPeer() },
		func(w *worldTrio, s, b *play) { t.Setenv("L2SOLO_BARTZ_STALLS", "") },
	} {
		w, s, b := stallWorld(t, 80)
		change(w, s, b)
		if err := w.market(now); err != nil || s.store != nil || s.sitting {
			t.Fatalf("opened after %p: %v", change, err)
		}
	}
}

func TestBartzGiranStallRollbackAndStop(t *testing.T) {
	w, s, _ := stallWorld(t, 80)
	now := time.Now()
	if err := w.market(now); err != nil || s.store == nil {
		t.Fatal("opening", err)
	}
	quote := s.store
	ack := make(chan error, 1)
	job := &stallOrder{result: ack}
	rejected := peerReceipt{seller: s.goodsSnapshot().bag(), err: errRefused}
	if err := job.finish(s, rejected, now); err != nil || <-ack != errRefused || s.store != quote {
		t.Fatal("rollback evicted seller", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan peerReceipt, 1)
	w.peerTrade.pending = &peerTransfer{seller: s, retail: job, cancel: cancel, done: done}
	go func() { <-ctx.Done(); done <- peerReceipt{err: ctx.Err()} }()
	w.stopPeerTrade()
	if w.peerTrade.pending != nil || <-ack != context.Canceled {
		t.Fatal("customer left waiting on shutdown")
	}
}
