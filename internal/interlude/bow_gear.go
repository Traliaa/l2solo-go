// Adapted from CT0 Inventory.equipItem and its bow listener. See NOTICE.
package interlude

import (
	"context"
	"slices"

	"l2solo/internal/storage"
)

func (b bag) hasBow() bool {
	for _, v := range b {
		if v.EquippedSlot == 7 {
			return v.def.bow
		}
	}
	return false
}

// The left hand is cleared before matching ammunition, even if it held a shield.
func (b bag) quiverFor(target *held) *held {
	if !target.def.bow || target.EquippedSlot >= 0 {
		return nil
	}
	for i := range b {
		v := &b[i]
		if (v.EquippedSlot == -1 || v.EquippedSlot == 8) && v.def.arrow && v.def.grade == target.def.grade && v.Quantity > 0 {
			return v
		}
	}
	return nil
}

// Lock the old hands and both replacement objects before changing either slot.
// The caller publishes the new paperdoll only after the transaction commits.
func (s *play) switchQuiver(ctx context.Context, q *storage.Queries, target *held) (*held, error) {
	id := s.selected.ObjectID
	b := s.bag()
	arrow := b.quiverFor(target)
	for _, candidate := range []*held{target, arrow} {
		if candidate == nil {
			continue
		}
		if err := s.lockHands(ctx, q, candidate); err != nil {
			return nil, err
		}
	}
	_, err := q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: id, EquippedSlot: 8})
	if err != nil || arrow == nil {
		return nil, err
	}
	n, err := q.WearInterludeItem(ctx, storage.WearInterludeItemParams{OwnerName: s.user, CharacterID: id, ObjectID: arrow.ObjectID, EquippedSlot: 8})
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, errRefused
	}
	return arrow, nil
}

func (s *play) lockHands(ctx context.Context, q *storage.Queries, candidate *held) error {
	id := s.selected.ObjectID
	b := s.bag()
	rows, err := q.LockBowItems(ctx, storage.LockBowItemsParams{OwnerName: s.user, CharacterID: id, ObjectID: candidate.ObjectID})
	if err != nil {
		return err
	}
	return b.checkGearRows(rows, candidate, 7, 8)
}

func (s *play) lockArmor(ctx context.Context, q *storage.Queries, candidate *held) error {
	id := s.selected.ObjectID
	b := s.bag()
	rows, err := q.LockArmorItems(ctx, storage.LockArmorItemsParams{OwnerName: s.user, CharacterID: id, ObjectID: candidate.ObjectID})
	if err != nil {
		return err
	}
	return b.checkGearRows(rows, candidate, 10, 11)
}

func (b bag) checkGearRows(rows []storage.InterludeItem, candidate *held, first, second int32) error {
	expected := 0
	for _, v := range b {
		if v.EquippedSlot == first || v.EquippedSlot == second || v.ObjectID == candidate.ObjectID {
			expected++
			if !slices.Contains(rows, v.InterludeItem) {
				return errRefused
			}
		}
	}
	if len(rows) != expected {
		return errRefused
	}
	return nil
}
