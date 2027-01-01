// CT0 Item.decreaseMana and ItemManaTaskManager.
package interlude

import (
	"context"
	"fmt"
	"time"

	"l2solo/internal/storage"
)

func (s *play) startShadow(id int32, due time.Time) {
	if s.shadowDue == nil {
		s.shadowDue = make(map[int32]time.Time)
	}
	if _, ok := s.shadowDue[id]; !ok {
		s.shadowDue[id] = due
	}
}

func (s *play) resumeShadow(now time.Time) {
	s.shadowDue = nil
	for _, item := range s.bag() {
		if item.ShadowMinutes > 0 && item.EquippedSlot == 7 {
			s.startShadow(item.ObjectID, now.Add(time.Duration(item.ShadowTickMs)*time.Millisecond))
		}
	}
}

// Save the fraction of the online minute. A reconnect cannot refill it.
func (s *play) pauseShadow(ctx context.Context, now time.Time) error {
	for id, due := range s.shadowDue {
		for i := range s.bag() {
			item := &s.bag()[i]
			if item.ObjectID != id || item.EquippedSlot != 7 {
				continue
			}
			ms := int32(max(0, min(time.Minute, due.Sub(now))).Milliseconds())
			if err := s.storeShadow(ctx, s.game.q, item, item.ShadowMinutes, ms); err != nil {
				return err
			}
			item.ShadowTickMs = ms
		}
	}
	return nil
}

func (s *play) storeShadow(ctx context.Context, q *storage.Queries, item *held, minutes, ms int32) error {
	var n int64
	var err error
	if minutes == 0 {
		n, err = q.ExpireShadowWeapon(ctx, storage.ExpireShadowWeaponParams{CharacterID: s.selected.ObjectID, OwnerName: s.user, ObjectID: item.ObjectID, Previous: item.ShadowMinutes})
	} else {
		n, err = q.SetShadowMinutes(ctx, storage.SetShadowMinutesParams{CharacterID: s.selected.ObjectID, OwnerName: s.user, ObjectID: item.ObjectID, Previous: item.ShadowMinutes, Minutes: minutes, TickMs: ms})
	}
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("shadow weapon changed: %d", item.ObjectID)
	}
	return nil
}

func (s *play) shadowTick(now time.Time) error {
	if !s.inside || s.selected == nil {
		return nil
	}
	for id, due := range s.shadowDue {
		if !now.After(due) {
			continue
		}
		var item *held
		for i := range s.bag() {
			if s.bag()[i].ObjectID == id {
				item = &s.bag()[i]
				break
			}
		}
		if item == nil {
			delete(s.shadowDue, id)
			continue
		}
		worn := item.EquippedSlot == 7
		// A queued task still runs once after unequip, without rescheduling.
		cost := 1
		if worn {
			cost += int(now.Sub(due) / time.Minute)
		}
		left := max(0, item.ShadowMinutes-int32(cost))
		if err := s.storeShadow(s.ctx, s.game.q, item, left, 60000); err != nil {
			return err
		}
		if left == 0 {
			if err := s.shadowExpired(id, worn); err != nil {
				return err
			}
			continue
		}
		item.ShadowMinutes = left
		item.ShadowTickMs = 60000
		if worn {
			s.shadowDue[id] = due.Add(time.Duration(cost) * time.Minute)
		} else {
			delete(s.shadowDue, id)
		}
		if err := s.send(s.bag().list(0)); err != nil {
			return err
		}
	}
	return nil
}

func (s *play) shadowExpired(id int32, worn bool) error {
	delete(s.shadowDue, id)
	if err := s.loadBags(s.ctx); err != nil {
		return err
	}
	if worn {
		s.fishCharged = false
		if err := s.resetWeaponShots(); err != nil {
			return err
		}
		s.clampGear()
	}
	return s.send(s.bag().list(0), s.info())
}
