package interlude

import (
	"testing"
	"time"
)

func TestBartzGiranProduction(t *testing.T) {
	now := time.Now()
	w, _, smith := specialtyWorld(t, now)
	t.Setenv("L2SOLO_BARTZ_PRODUCTION", "1")
	o := w.giranSupplyOffer(now)
	if o.recipe != 99 || o.qty != 4 || o.buyer != smith {
		t.Fatal("missing recipe link", o)
	}
	eligible := func() bool {
		p, r := w.giranBatch(smith, o.recipe, o.item, now)
		return p == w.parties[1] && r.ID == o.recipe
	}
	if eligible() {
		t.Fatal("unpaid shortfall")
	}
	smith.findItem(1867).Quantity += o.qty
	if !eligible() {
		t.Fatal("duplicate ingredient count")
	}
	mp := smith.mp
	if err := w.finishGiranProduction(smith, o.recipe, o.item, now); err != nil || smith.count(1867) != 6 ||
		smith.mp != mp || smith.count(6105) != 0 || smith.store != nil {
		t.Fatal("production without database", err)
	}
	if p, _ := w.giranBatch(smith, 99, 1868, now); p != nil {
		t.Fatal("wrong purchase")
	}
	smith.mp = 0
	if eligible() {
		t.Fatal("insufficient MP")
	}
	smith.mp = mp
	smith.botBook = nil
	if eligible() {
		t.Fatal("lost recipe")
	}
	smith.botBook = []int32{99}
	w.parties[1].trip = &courseTrip{}
	if eligible() {
		t.Fatal("busy")
	}
	w.parties[1].trip = nil
	t.Setenv("L2SOLO_BARTZ_PRODUCTION", "")
	if eligible() {
		t.Fatal("disabled")
	}
}

func TestBartzGiranProductionListing(t *testing.T) {
	now := time.Now()
	w, _, smith := specialtyWorld(t, now)
	t.Setenv("L2SOLO_BARTZ_PRODUCTION", "1")
	r := w.g.recipes[99]
	if err := w.listGiranProduct(smith, r, now); err != nil || smith.store != nil {
		t.Fatal("missing product", err)
	}
	smith.bags[smith.actor.id] = bag{peerPiece(smith, 57, 33, 49640), peerPiece(smith, 6105, 60, 1)}
	if _, lines := w.stallList(smith, now); len(lines) != 0 {
		t.Fatal("ordinary one-off sale", lines)
	}
	smith.findItem(6105).def.noTrade = true
	if err := w.listGiranProduct(smith, r, now); err != nil || smith.store != nil {
		t.Fatal("protected gear", err)
	}
	smith.findItem(6105).def.noTrade = false
	if err := w.listGiranProduct(smith, r, now); err != nil || smith.store == nil || len(smith.store.lines) != 1 ||
		smith.store.lines[0] != (goodsLine{object: 60, item: 6105, qty: 1, price: 1800}) || smith.actor.view.Load().store != smith.store {
		t.Fatal("single manufactured product", err, smith.store)
	}
	if p, _ := w.giranBatch(smith, 99, 1867, now); p != nil {
		t.Fatal("duplicate craft")
	}
}
