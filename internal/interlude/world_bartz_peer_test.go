package interlude

import (
	"context"
	"errors"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func peerGearWorld(t *testing.T) (*worldTrio, *play, *play) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_PEER", "1")
	s, b := shieldPair(t, shieldSkill(1040), 80)
	g := s.game
	g.server.ID = 1
	cls := g.classes[0]
	cls.maxLoad = 10000
	g.classes[0] = cls
	helmet := kitArmor(6, 80)
	helmet.price, helmet.mask = 2000, 64
	g.defs = itemDefs{57: {slot: -1, stackable: true}, 6105: helmet}
	w := &worldTrio{g: g}
	w.campus.gates = []*npc{{point: position(s.selected), data: &npcData{Type: "Gatekeeper"}}}
	for i, p := range []*play{s, b} {
		p.worldBot, p.actor.mapBot = true, true
		p.user = []string{"w1_starter_4", "w1_starter_5"}[i]
		p.actor.owner, p.selected.OwnerName = p.user, p.user
		p.bags = map[int32]bag{}
		p.ctx = t.Context()
		w.members = append(w.members, p)
		w.parties = append(w.parties, &huntingParty{members: []*play{p}})
	}
	s.bags[s.actor.id] = bag{peerPiece(s, 6105, 14, 1), peerPiece(s, 6105, 15, 1)}
	b.bags[b.actor.id] = bag{peerPiece(b, 57, 20, 50000)}
	return w, s, b
}

func peerPiece(s *play, id, object, qty int32) held {
	return held{storage.InterludeItem{CharacterID: s.actor.id, ItemID: id, ObjectID: object, Quantity: qty, EquippedSlot: -1}, s.game.defs[id]}
}

func TestBartzPeerSelection(t *testing.T) {
	w, s, b := peerGearWorld(t)
	now := time.Now()
	o := w.peerBest(now)
	if o.seller != s || o.buyer != b || o.price != 1600 || o.item != 6105 || o.object != 15 || !w.peerValid(o, now) {
		t.Fatal("expected second spare", o, w.peerFree(s, now), w.peerFree(b, now), peerNear(s, b))
	}
	for _, change := range []func(*worldTrio, *play, *play){
		func(w *worldTrio, s, b *play) { w.campus.gates = nil },
		func(w *worldTrio, s, b *play) { s.selected.OwnerName = b.user },
		func(w *worldTrio, s, b *play) { s.worldBot = false },
		func(w *worldTrio, s, b *play) { b.qaPilot = true },
		func(w *worldTrio, s, b *play) { s.health = s.base().hp * .55 },
		func(w *worldTrio, s, b *play) { b.sitting = true },
		func(w *worldTrio, s, b *play) { b.selected.PosX = s.selected.PosX + 151 },
		func(w *worldTrio, s, b *play) { delete(s.peers, b.actor.id) },
		func(w *worldTrio, s, b *play) { w.parties[1].trip = &courseTrip{} },
		func(w *worldTrio, s, b *play) { w.campus.vendors = []vendorItem{{offer: offer{id: 6105, price: 1599}}} },
		func(w *worldTrio, s, b *play) { s.bag()[0].EquippedSlot = 6 },
		func(w *worldTrio, s, b *play) { s.bag()[1].EnchantLevel = 1 },
		func(w *worldTrio, s, b *play) { s.bag()[1].def.price = 50001 },
		func(w *worldTrio, s, b *play) { s.bag()[1].def.noTrade = true },
		func(w *worldTrio, s, b *play) { s.bag()[1].def.category = 3 },
		func(w *worldTrio, s, b *play) { s.bag()[1].def.grade = "D" },
		func(w *worldTrio, s, b *play) { s.bag()[1].def.heavy, s.bag()[1].def.robe = false, true },
		func(w *worldTrio, s, b *play) { b.bag()[0].Quantity = 6599 },
		func(w *worldTrio, s, b *play) { b.bags[b.actor.id] = append(b.bag(), make(bag, 73)...) },
		func(w *worldTrio, s, b *play) { s.bag()[1].def.weight = 8000 },
		func(w *worldTrio, s, b *play) { b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 6105, 21, 1)) },
	} {
		ww, ss, bb := peerGearWorld(t)
		change(ww, ss, bb)
		if got := ww.peerBest(now); got.buyer != nil {
			t.Fatalf("unsafe offer after %p: %+v", change, got)
		}
	}
	b.bag()[0].Quantity = 6600
	if !w.peerValid(o, now) {
		t.Fatal("exact reserve")
	}
	b.bag()[0].Quantity--
	if w.peerValid(o, now) {
		t.Fatal("stale quote")
	}
}

func TestBartzPeerBestUpgrade(t *testing.T) {
	w, s, b := peerGearWorld(t)
	now := time.Now()
	strong := kitArmor(6, 90)
	strong.price = 2000
	w.g.defs[6106] = strong
	s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 6106, 16, 1), peerPiece(s, 6106, 17, 1))
	if w.peerBest(now).item != 6106 {
		t.Fatal("stronger equal-cost upgrade ignored")
	}
	b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 6106, 21, 1))
	b.bag()[1].EquippedSlot = 6
	if w.peerBest(now).buyer != nil {
		t.Fatal("no real improvement")
	}
}

func TestBartzPeerPulse(t *testing.T) {
	w, s, b := peerGearWorld(t)
	now := time.Now()
	t.Setenv("L2SOLO_BARTZ_PEER", "")
	if err := w.market(now); err != nil || w.peerTrade.pending != nil {
		t.Fatal("disabled", err)
	}
	t.Setenv("L2SOLO_BARTZ_PEER", "1")
	w.qa = true
	if err := w.market(now); err != nil || w.peerTrade.pending != nil {
		t.Fatal("QA", err)
	}
	w.qa = false
	w.g.server.ID = 2
	if err := w.market(now); err != nil || w.peerTrade.pending != nil {
		t.Fatal("other world", err)
	}
	w.g.server.ID = 1
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan peerReceipt, 1)
	w.peerTrade.pending = &peerTransfer{buyer: b, seller: s, done: done, cancel: cancel}
	if err := w.market(now); err != nil || !w.peerTrade.busy(w.parties[0]) || !w.peerTrade.busy(w.parties[1]) || w.peerTrade.busy(&huntingParty{}) {
		t.Fatal("pending transfer must leave other parties running", err)
	}
	buyer, seller := b.goodsSnapshot(), s.goodsSnapshot()
	buyer.bag()[0].Quantity -= 1600
	if b.count(57) != 50000 {
		t.Fatal("private snapshot mutated live buyer")
	}
	done <- peerReceipt{paid: true, product: 6105, buyer: append(buyer.bag(), peerPiece(b, 6105, 21, 1)), seller: append(seller.bag()[:1], peerPiece(s, 57, 22, 1600))}
	if err := w.market(now); err != nil || w.peerTrade.pending != nil || ctx.Err() == nil || b.count(57) != 48400 || s.count(57) != 1600 || b.gearUpgrade() != 21 {
		t.Fatal("receipt", err)
	}
	b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 6105, 23, 1))
	if len(w.peerLots(b, now)) != 0 || len(w.peerLots(b, now.Add(30*time.Minute))) != 1 {
		t.Fatal("anti-resale window")
	}
	done <- peerReceipt{err: errors.New("read unavailable")}
	w.peerTrade.pending = &peerTransfer{buyer: b, seller: s, done: done, cancel: cancel}
	if err := w.market(now); err == nil || w.peerTrade.pending != nil || b.count(57) != 48400 || s.count(57) != 1600 {
		t.Fatal("discard incomplete receipt")
	}
}
