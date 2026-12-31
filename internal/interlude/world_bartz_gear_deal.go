package interlude

import (
	"os"
	"time"
)

// GearDeal.finish. A CT0 purchase creates a fresh object on the buyer's
// side. Compare the receipt to the live pre-payment bag before publishing
// it, never try an old instance of the same template.
func (t *worldTrio) receivedArmor(job *peerTransfer, r peerReceipt, now time.Time) int32 {
	if !r.paid || r.err != nil || job.retail != nil || job.resale != nil || job.recipe != 0 ||
		t.qa || os.Getenv("L2SOLO_BARTZ_GEAR_DEAL") != "1" || !bartzPeerEnabled(t.g) && !bartzGiranEnabled(t.g) {
		return 0
	}
	d := t.g.defs[r.product]
	switch d.slot {
	case 6, 9, 10, 11, 12:
	default:
		return 0
	}
	if r.product <= 0 || r.product == 57 || d.kind != 1 || d.category != 1 || d.mask != 1<<d.slot || d.stackable || d.temporary {
		return 0
	}
	b, s := job.buyer, job.seller
	if !t.peerFree(b, now) || !t.peerFree(s, now) || b.user == s.user || b.actor.id == s.actor.id ||
		b.ctx == nil || b.ctx.Err() != nil || s.ctx == nil || s.ctx.Err() != nil || b.giranShiftThreat() || b.bag().dressed() ||
		!wearableGrade(d.grade, b.base().level) || !bartzSuitable(classFamily(b.selected.ClassID), d) {
		return 0
	}
	var id int32
	seen := make(map[int32]bool, len(r.buyer))
	for _, h := range r.buyer {
		if seen[h.ObjectID] {
			return 0
		}
		seen[h.ObjectID] = true
		if h.EquippedSlot == d.slot || d.slot == 11 && h.EquippedSlot == 10 && h.def.mask == 0x8000 {
			return 0
		}
		if h.ItemID != r.product {
			continue
		}
		if id != 0 || h.ObjectID <= 0 || h.CharacterID != b.actor.id || h.EquippedSlot != -1 || h.Quantity != 1 || h.EnchantLevel != 0 ||
			h.def.slot != d.slot || h.def.mask != d.mask || h.def.category != d.category || h.def.grade != d.grade || !bartzSuitable(classFamily(b.selected.ClassID), h.def) {
			return 0
		}
		id = h.ObjectID
	}
	if id == 0 {
		return 0
	}
	for _, h := range b.bag() {
		if h.ItemID == r.product || h.ObjectID == id || h.EquippedSlot == d.slot {
			return 0
		}
	}
	return id
}

// Run on the world loop with both committed bags already installed,
// before the anti-resale cooldown starts. UseItem has its own transaction.
func (t *worldTrio) wearDealArmor(b *play, id int32, now time.Time, send func(packet) error) error {
	h := b.marketItem(id, 1, 0)
	if h == nil || !t.peerGearAllowed(b, *h, now) || b.gearUpgrade() != id {
		return nil
	}
	return b.wearUpgrade(id, send)
}
