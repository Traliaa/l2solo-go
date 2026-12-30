package interlude

import (
	"context"
	"errors"
	"math"
	"time"

	"l2solo/internal/storage"
)

// RequestCrystallizeItem uses the full ItemTemplate count, unlike a broken enchant.
func (h held) crystalYield() (id, count, required int32) {
	d, l := h.def, h.EnchantLevel
	if h.Quantity != 1 || d.stackable || d.temporary || d.noDestroy || d.category == 3 || d.crystalBase <= 0 || l < 0 || l > 16 || h.ItemID >= 6611 && h.ItemID <= 6621 || h.ItemID >= 9388 && h.ItemID <= 9390 || h.ItemID == 6842 {
		return 0, 0, 0
	}
	g, ok := crystalGrades[d.grade]
	if !ok {
		return 0, 0, 0
	}
	bonus := g.armor * (l + 2*max(0, l-3))
	if d.slot == 7 {
		bonus = g.weapon * (l + max(0, l-3))
	}
	if d.crystalBase > math.MaxInt32-bonus {
		return 0, 0, 0
	}
	return g.id, d.crystalBase + bonus, g.id - 1457
}

func (s *play) crystallize(b packet) error {
	fail := func() error { return s.send(packet{37}) }
	if len(b) != 9 || b[0] != 0x72 || le.Uint32(b[5:]) != 1 || !s.shopIdle() || s.stall != nil || s.store != nil || s.managing || s.storeMenu != 0 || s.enchantObject != 0 || s.mount != 0 || s.worldBot && (!s.qaPilot || !s.qaCrystal.using) || s.localMapBot || s.actor.match.Load() != nil {
		return fail()
	}
	h := s.marketItem(int32(le.Uint32(b[1:])), 1, 0x72)
	if h == nil || s.worldBot && !s.qaSpareCrystal(h) {
		return fail()
	}
	item := *h
	id, count, need := item.crystalYield()
	if count == 0 || !s.game.defs[id].stackable {
		return fail()
	}
	var rank int32
	for _, d := range s.learned {
		if d.ID == 248 && d.Mode == "P" {
			rank = d.DisplayLevel
		}
	}
	if rank < need || rank > 5 {
		return s.send(packet{0x64}.ints(562, 0), packet{37})
	}
	// FloodProtectorTransactionInterval in CT0 is ten 100 ms ticks.
	now := s.commandTime()
	if now.Before(s.crystalReady) {
		return fail()
	}
	s.crystalReady = now.Add(time.Second)
	slot := item.EquippedSlot
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		actor := s.selected.ObjectID
		class, err := q.LockFighterTraining(ctx, storage.LockFighterTrainingParams{OwnerName: s.user, ObjectID: actor})
		if err != nil {
			return err
		}
		if class != s.selected.ClassID {
			return errRefused
		}
		rows, err := q.LearnedSkills(ctx, storage.LearnedSkillsParams{OwnerName: s.user, ObjectID: actor})
		if err != nil {
			return err
		}
		learned := false
		for _, v := range rows {
			if v.SkillID == 248 && v.SkillLevel == rank {
				learned = true
			}
		}
		if !learned {
			return errRefused
		}
		if err = s.lockGoods(ctx, q); err != nil {
			return err
		}
		if s.worldBot {
			if err = s.qaCrystalStage(ctx, q); err != nil {
				return err
			}
		}
		clear := func(slot int32) (int64, error) {
			return q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: actor, EquippedSlot: slot})
		}
		if slot >= 0 {
			n, e := clear(slot)
			if e != nil {
				return e
			}
			if n != 1 {
				return errRefused
			}
			item.EquippedSlot = -1
			if slot == 7 && item.def.bow {
				if _, e = clear(8); e != nil {
					return e
				}
			}
		}
		if err = s.takeGoods(ctx, q, &item, 1); err != nil {
			return err
		}
		return s.give(ctx, q, id, count)
	})
	if errors.Is(err, errRefused) {
		return fail()
	}
	if err != nil {
		return err
	}
	if slot >= 0 {
		if slot == 7 {
			if err = s.resetWeaponShots(); err != nil {
				return err
			}
		}
		s.clampGear()
		s.publishPeer()
		if err = s.send(s.base().skillList()); err != nil {
			return err
		}
	}
	if err = s.goodsUpdate(); err != nil {
		return err
	}
	return s.send(packet{0x64}.ints(1258, 1, 3, item.ItemID), packet{0x64}.ints(53, 2, 3, id, 1, count))
}
