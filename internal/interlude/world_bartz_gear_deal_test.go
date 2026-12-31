package interlude

import (
	"context"
	"errors"
	"testing"
	"time"
)

func gearDealFixture(t *testing.T) (*worldTrio, *peerTransfer, peerReceipt) {
	t.Helper()
	w, s, b := peerGearWorld(t)
	t.Setenv("L2SOLO_BARTZ_GEAR_DEAL", "1")
	job := &peerTransfer{seller: s, buyer: b}
	result := peerReceipt{paid: true, product: 6105, buyer: bag{peerPiece(b, 57, 20, 48400), peerPiece(b, 6105, 21, 1)}, seller: bag{peerPiece(s, 6105, 14, 1), peerPiece(s, 57, 22, 1600)}}
	return w, job, result
}

func TestBartzGearDealWear(t *testing.T) {
	w, j, r := gearDealFixture(t)
	b := j.buyer
	now := time.Now()
	id := w.receivedArmor(j, r, now)
	if id != 21 {
		t.Fatal("wrong receipt", id)
	}
	b.bags[b.actor.id] = r.buyer
	calls := 0
	send := func(p packet) error {
		calls++
		if len(p) != 9 || p[0] != 0x14 || le.Uint32(p[1:]) != 21 || le.Uint32(p[5:]) != 0 {
			t.Fatal("unexpected command", p)
		}
		return nil // Simulate an ordinary refused UseItem.
	}
	if err := w.wearDealArmor(b, id, now, send); err != nil || calls != 1 || b.count(6105) != 1 || b.count(57) != 48400 {
		t.Fatal("refusal changed paid items", calls, err)
	}
	if w.receivedArmor(j, r, now) != 0 {
		t.Fatal("replayed receipt")
	}
	if err := w.wearDealArmor(b, 20, now, send); err != nil || calls != 1 {
		t.Fatal("substitution", calls, err)
	}
	b.bag()[1].EquippedSlot = 6
	if err := w.wearDealArmor(b, id, now, send); err != nil || calls != 1 {
		t.Fatal("toggled gear", calls, err)
	}
}

func TestBartzGearDealEligibility(t *testing.T) {
	now := time.Now()
	w, j, r := gearDealFixture(t)
	t.Setenv("L2SOLO_BARTZ_GEAR_DEAL", "")
	if w.receivedArmor(j, r, now) != 0 {
		t.Fatal("default enabled")
	}
	t.Setenv("L2SOLO_BARTZ_GEAR_DEAL", "1")
	t.Setenv("L2SOLO_BARTZ_PEER", "")
	t.Setenv("L2SOLO_BARTZ_GIRAN", "")
	if w.receivedArmor(j, r, now) != 0 {
		t.Fatal("market disabled")
	}
	t.Setenv("L2SOLO_BARTZ_GIRAN", "1")
	if w.receivedArmor(j, r, now) != 21 {
		t.Fatal("Giran")
	}
	for name, change := range map[string]func(*worldTrio, *peerTransfer, *peerReceipt){
		"world":  func(w *worldTrio, j *peerTransfer, r *peerReceipt) { w.g.server.ID = 2 },
		"QA":     func(w *worldTrio, j *peerTransfer, r *peerReceipt) { w.qa = true },
		"human":  func(w *worldTrio, j *peerTransfer, r *peerReceipt) { j.seller.worldBot = false },
		"pilot":  func(w *worldTrio, j *peerTransfer, r *peerReceipt) { j.buyer.qaPilot = true },
		"moving": func(w *worldTrio, j *peerTransfer, r *peerReceipt) { j.buyer.move.path = []point{{x: 100}} },
		"closing": func(w *worldTrio, j *peerTransfer, r *peerReceipt) {
			ctx, cancel := context.WithCancel(j.buyer.ctx)
			cancel()
			j.buyer.ctx = ctx
		},
		"combat":   func(w *worldTrio, j *peerTransfer, r *peerReceipt) { j.buyer.botQuarry = &npc{} },
		"rollback": func(w *worldTrio, j *peerTransfer, r *peerReceipt) { r.paid = false },
		"error":    func(w *worldTrio, j *peerTransfer, r *peerReceipt) { r.err = errors.New("commit uncertain") },
		"resale":   func(w *worldTrio, j *peerTransfer, r *peerReceipt) { j.resale = &giranJourney{} },
		"craft":    func(w *worldTrio, j *peerTransfer, r *peerReceipt) { j.recipe = 1 },
		"stall":    func(w *worldTrio, j *peerTransfer, r *peerReceipt) { j.retail = &stallOrder{} },
		"foreign":  func(w *worldTrio, j *peerTransfer, r *peerReceipt) { r.buyer[1].CharacterID++ },
		"duplicate": func(w *worldTrio, j *peerTransfer, r *peerReceipt) {
			r.buyer = append(r.buyer, peerPiece(j.buyer, 6105, 22, 1))
		},
		"substitution": func(w *worldTrio, j *peerTransfer, r *peerReceipt) { r.buyer[1].ObjectID = 20 },
		"occupied": func(w *worldTrio, j *peerTransfer, r *peerReceipt) {
			h := peerPiece(j.buyer, 6106, 25, 1)
			h.EquippedSlot = 6
			r.buyer = append(r.buyer, h)
		},
		"enchanted": func(w *worldTrio, j *peerTransfer, r *peerReceipt) { r.buyer[1].EnchantLevel = 1 },
		"old": func(w *worldTrio, j *peerTransfer, r *peerReceipt) {
			j.buyer.bags[j.buyer.actor.id] = append(j.buyer.bag(), peerPiece(j.buyer, 6106, 21, 1))
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, j, r := gearDealFixture(t)
			change(w, j, &r)
			if id := w.receivedArmor(j, r, now); id != 0 {
				t.Fatal("unsafe receipt", id)
			}
		})
	}
}

func TestBartzGearDealArmor(t *testing.T) {
	w, j, r := gearDealFixture(t)
	orig := w.g.defs[6105]
	for _, mutate := range []func(*itemDef){
		func(d *itemDef) { d.slot, d.mask = 7, 128 }, func(d *itemDef) { d.slot, d.mask = 8, 256 },
		func(d *itemDef) { d.slot, d.mask = 1, 6 }, func(d *itemDef) { d.slot, d.mask = 10, 0x8000 },
		func(d *itemDef) { d.temporary = true }, func(d *itemDef) { d.category = 3 }, func(d *itemDef) { d.stackable = true },
		func(d *itemDef) { d.grade = "D" }, func(d *itemDef) { d.heavy, d.robe = false, true },
	} {
		d := orig
		mutate(&d)
		w.g.defs[6105] = d
		r.buyer[1].def = d
		if id := w.receivedArmor(j, r, time.Now()); id != 0 {
			t.Fatal("unsafe armor", id, d)
		}
	}
}
