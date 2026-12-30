// Adapted from CT0 0.1.27 Q00103 and Quest.getRandomPartyMemberState. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

// Q00103 selects from all started quests, not only the killer's condition.
// A voucher belongs to the killer, but the fragments go to the winner.
// For zombies Java instead swaps the killer's oil and advances the winner.
func (s *play) craftsmanKill(n *npc) error {
	if !s.ownsCharacter() {
		return nil
	}
	zombie := n.data.ID == 20015 || n.data.ID == 20020
	required := int32(970)
	if zombie {
		required = 972
	}
	if s.count(required) == 0 {
		return nil
	}
	group := s.actor.roster()
	c := s.weightedRecipient(n, func(a *participant) *sealRun { return a.craftsman.Load() })
	if c.run == nil {
		return nil
	}
	if zombie && (s.pathRoll(10) >= 5 || distance3(position(s.selected), n.location()) > float64(1500+s.actor.questRadius+int(n.data.Radius.Value))) {
		return nil
	}
	if err := s.applyCraftDrop(c, group, required); err != nil {
		if errors.Is(err, errRefused) {
			return nil
		}
		return err
	}
	return s.syncPartyLoot()
}

func (s *play) applyCraftDrop(c sealCandidate, group *partyRoster, required int32) error {
	zombie := required == 972
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	next := c.run.stage
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		// Concurrent kills in the same group lock both characters in ID order.
		first, last := s.actor, c.a
		if last.id < first.id {
			first, last = last, first
		}
		for _, a := range []*participant{first, last} {
			if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: a.id, OwnerName: a.owner}); err != nil {
				return err
			}
			if first == last {
				break
			}
		}
		if c.a.craftsman.Load() != c.run || c.a.here.Load() == nil || c.a != s.actor && (group == nil || s.actor.roster() != group || c.a.roster() != group) {
			return errRefused
		}
		stock, err := q.LockMarketBag(ctx, s.actor.id)
		if err != nil {
			return err
		}
		found := false
		for _, v := range stock {
			if v.EquippedSlot < 0 && v.ItemID == required && v.Quantity > 0 {
				found = true
				if zombie {
					if err := s.spend(ctx, q, &held{InterludeItem: v}, v.Quantity); err != nil {
						return err
					}
				}
			}
		}
		if !found {
			return errRefused
		}
		if zombie {
			if err := s.give(ctx, q, 973, 1); err != nil {
				return err
			}
			next = 7
		} else {
			if c.a != s.actor {
				stock, err = q.LockMarketBag(ctx, c.a.id)
				if err != nil {
					return err
				}
			}
			complete, err := giveBone(ctx, q, c.a, stock)
			if err != nil {
				return err
			}
			if complete {
				next = 4
			}
		}
		changed, err := q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: c.a.owner, ObjectID: c.a.id, QuestID: 103, PreviousStage: c.run.stage, NextStage: next})
		if err != nil {
			return err
		}
		if changed != 1 {
			return errRefused
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Never mutate another session's journal or bag. A cancellation or a
	// later attempt must not be overwritten by this commit notification.
	run := c.run
	if next != run.stage {
		run = &sealRun{stage: next}
		c.a.craftsman.CompareAndSwap(c.run, run)
	}
	run.dirty.Store(true)
	c.a.lootDirty.Store(true)
	if zombie {
		s.actor.lootDirty.Store(true)
	}
	return nil
}

func giveBone(ctx context.Context, q *storage.Queries, a *participant, stock []storage.InterludeItem) (bool, error) {
	var count, object int32
	for _, v := range stock {
		if v.ItemID == 1107 {
			count += v.Quantity
			object = v.ObjectID
		}
	}
	if count >= 10 {
		return true, nil
	}
	if object == 0 {
		if err := a.checkQuestSlots(ctx, q, len(stock)+1); err != nil {
			return false, err
		}
		_, err := q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: a.owner, ObjectID: a.id, TemplateID: 1107, Amount: 1})
		return false, err
	}
	_, err := q.AddInterludeStack(ctx, storage.AddInterludeStackParams{OwnerName: a.owner, CharacterID: a.id, ObjectID: object, ItemID: 1107, Amount: 1})
	return count == 9, err
}
