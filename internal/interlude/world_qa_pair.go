package interlude

import "l2solo/internal/storage"

type qaPairState struct {
	blocked map[int32]bool
	restore storage.InterludeItem
	first   int32
}

func (q *qaPairState) block(id int32) {
	if q.blocked == nil {
		q.blocked = make(map[int32]bool)
	}
	q.blocked[id] = true
}

// One delayed attempt on the next idle gear tick. Never toggle an
// already worn object or replace a new occupant of either slot.
func (s *play) retryQAPair(send func(packet) error) error {
	q := &s.qaPair
	old, first := q.restore, q.first
	if (!s.qaPilot && !s.bartzKit()) || old.ObjectID == 0 {
		return nil
	}
	q.restore, q.first = storage.InterludeItem{}, 0
	b := s.bag()
	var target *held
	for i := range b {
		if b[i].InterludeItem == old {
			target = &b[i]
			break
		}
	}
	if target == nil || old.CharacterID != s.selected.ObjectID || old.EquippedSlot != -1 {
		return nil
	}
	slot := target.def.slot
	if slot != 1 && slot != 4 {
		return nil
	}
	found := false
	for _, v := range b {
		if v.EquippedSlot == slot+1 {
			return nil
		}
		if v.EquippedSlot == slot && v.ObjectID == first {
			found = true
		}
	}
	if !found {
		return nil
	}
	if err := send(packet{0x14}.ints(old.ObjectID, 0)); err != nil {
		return err
	}
	if target.EquippedSlot != slot+1 {
		q.block(old.ObjectID)
	}
	return nil
}

func qaReplaceSecond(d itemDef, first, second *held) bool {
	if first == nil || second == nil || d.category != 2 {
		return false
	}
	if (d.slot != 1 || d.mask != 6) && (d.slot != 4 || d.mask != 48) {
		return false
	}
	if first.def.category != 2 || second.def.category != 2 || first.def.mask != d.mask || second.def.mask != d.mask || second.EnchantLevel != 0 {
		return false
	}
	weak := second.def.stats["mDef"]
	return first.def.stats["mDef"] > weak && d.stats["mDef"] > weak
}

// UseItem prefers the first slot when both are occupied. A paired
// upgrade targeting the second slot needs an explicit Unequip first.
func (s *play) wearUpgrade(id int32, send func(packet) error) error {
	use := packet{0x14}.ints(id, 0)
	if !s.qaPilot && !s.bartzKit() {
		return send(use)
	}
	b := s.bag()
	var candidate *held
	var worn [13]*held
	for i := range b {
		if b[i].ObjectID == id {
			candidate = &b[i]
		}
		if slot := b[i].EquippedSlot; slot >= 0 && slot < 13 {
			worn[slot] = &b[i]
		}
	}
	if candidate == nil || candidate.EquippedSlot >= 0 || s.qaPair.blocked[id] || s.qaPair.restore.ObjectID != 0 {
		return nil
	}
	slot := candidate.def.slot
	if slot != 1 && slot != 4 || !qaReplaceSecond(candidate.def, worn[slot], worn[slot+1]) {
		return send(use)
	}
	first, second := worn[slot], worn[slot+1]
	if err := send(packet{0x11}.ints(slot + 1)); err != nil {
		return err
	}
	// changeGear updates this session's bag in place only after commit.
	// A refused command may still return nil after sending ActionFailed.
	vacant := func() bool {
		if first.EquippedSlot != slot || second.EquippedSlot != -1 || candidate.EquippedSlot != -1 {
			return false
		}
		for _, v := range s.bag() {
			if v.EquippedSlot == slot+1 {
				return false
			}
		}
		return true
	}
	if !vacant() {
		s.qaPair.block(id)
		return nil
	}
	if err := send(use); err != nil {
		return err
	}
	if vacant() {
		s.qaPair.block(id)
		if err := send(packet{0x14}.ints(second.ObjectID, 0)); err != nil {
			return err
		}
		if vacant() {
			s.qaPair.restore, s.qaPair.first = second.InterludeItem, first.ObjectID
		}
	}
	return nil
}
