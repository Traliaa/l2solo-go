// CT0 Inventory.findArrowForBow and Player.reduceArrowCount. See NOTICE.
package interlude

import (
	"context"
	"slices"

	"l2solo/internal/storage"
)

func (b bag) arrowFor(grade string) *held {
	var first *held
	for i := range b {
		v := &b[i]
		matches := v.def.arrow && v.def.grade == grade && v.Quantity > 0
		if v.EquippedSlot == 8 {
			if matches {
				return v
			}
			return nil
		}
		if first == nil && v.EquippedSlot == -1 && matches {
			first = v
		}
	}
	return first
}

// Commit before announcing the attack. Neither impact nor a retry while the
// attack is pending can spend ammunition again.
func (s *play) consumeArrow(bow held) error {
	arrow := s.bag().arrowFor(bow.def.grade)
	if arrow == nil || s.game.kits == nil || s.game.db == nil {
		return errRefused
	}
	return s.exchange(func(ctx context.Context, q *storage.Queries) error {
		id := s.selected.ObjectID
		rows, err := q.LockBowItems(ctx, storage.LockBowItemsParams{OwnerName: s.user, CharacterID: id, ObjectID: arrow.ObjectID})
		if err != nil {
			return err
		}
		if len(rows) != 2 || !slices.Contains(rows, bow.InterludeItem) || !slices.Contains(rows, arrow.InterludeItem) {
			return errRefused
		}
		// spend operates on an unequipped stack. Keep the session untouched
		// until exchange commits and reloads the bag.
		stack := *arrow
		if stack.EquippedSlot == 8 {
			n, err := q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: id, EquippedSlot: 8})
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
			stack.EquippedSlot = -1
		}
		if err := s.spend(ctx, q, &stack, 1); err != nil {
			return err
		}
		if stack.Quantity == 1 {
			return nil
		}
		n, err := q.WearInterludeItem(ctx, storage.WearInterludeItemParams{OwnerName: s.user, CharacterID: id, ObjectID: stack.ObjectID, EquippedSlot: 8})
		if err != nil {
			return err
		}
		if n != 1 {
			return errRefused
		}
		return nil
	})
}
