// Q00999_T0Tutorial and NewbieHelper. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

type gift struct{ id, count int32 }

func (s *play) resumeTutorial(ctx context.Context) error {
	if s.game.tutorial == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	state, err := s.game.q.ReadTutorial(ctx, storage.ReadTutorialParams{ObjectID: s.selected.ObjectID, OwnerName: s.user})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	s.quest = state
	if state.Stage >= 3 && s.base().level < 6 {
		memo, err := s.game.q.ReadTutorialMemo(ctx, storage.ReadTutorialMemoParams{ObjectID: s.selected.ObjectID, OwnerName: s.user})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		s.tutorialMemo = memo
	}
	return nil
}

// Lock the transition before taking items. A duplicate request must not
// spend a second item or issue a second grant, even after a lost response.
func (s *play) transition(stage, take int32, gifts ...gift) error {
	if stage == s.quest.Stage && (stage < 3 || s.quest.GuideReward) {
		return errors.New("duplicate guide reward")
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	c := s.selected
	next := storage.InterludeTutorial{CharacterID: c.ObjectID, Stage: stage, GuideReward: s.quest.GuideReward || stage == s.quest.Stage}
	var changed int64
	if s.quest.Stage == 0 && stage == 1 {
		changed, err = q.StartTutorial(ctx, storage.StartTutorialParams{ObjectID: c.ObjectID, OwnerName: s.user})
	} else {
		changed, err = q.AdvanceTutorial(ctx, storage.AdvanceTutorialParams{ObjectID: c.ObjectID, OwnerName: s.user, NextStage: stage, PreviousStage: s.quest.Stage, NextGuide: next.GuideReward, PreviousGuide: s.quest.GuideReward})
	}
	if err != nil {
		return err
	}
	if changed != 1 {
		return errors.New("tutorial state changed")
	}
	exchange := stage == 3 && take == 6353
	if exchange {
		if err := s.setTutorialReminder(ctx, q, stage); err != nil {
			return err
		}
	}
	if take != 0 {
		n, e := q.TakeTutorialItem(ctx, storage.TakeTutorialItemParams{ObjectID: c.ObjectID, OwnerName: s.user, ItemID: take})
		if e != nil {
			return e
		}
		if n != 1 {
			return errors.New("tutorial item missing")
		}
	}
	for _, v := range gifts {
		if i := s.itemObject(v.id); i != 0 {
			_, err = q.AddInterludeStack(ctx, storage.AddInterludeStackParams{CharacterID: c.ObjectID, OwnerName: s.user, ObjectID: i, ItemID: v.id, Amount: v.count})
		} else {
			_, err = q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{ObjectID: c.ObjectID, OwnerName: s.user, TemplateID: v.id, Amount: v.count})
		}
		if err != nil {
			return err
		}
	}
	var gain storage.AwardInterludeRow
	master := stage == 4 && s.quest.Stage == 3
	if master {
		gain, err = q.GrantExperience(s.questContext(ctx), storage.AwardInterludeParams{ObjectID: c.ObjectID, OwnerName: s.user, GainSp: 50})
		if err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.quest = next
	if exchange {
		s.tutorialMemo = 3
	}
	if master {
		c.Sp, c.Xp = gain.Sp, gain.Xp
	}
	if take == 0 && len(gifts) == 0 {
		return nil
	}
	if err = s.loadBags(ctx); err != nil {
		return err
	}
	return s.send(s.bag().list(0), s.info())
}

func (s *play) setTutorialReminder(ctx context.Context, q *storage.Queries, stage int32) error {
	n, err := q.SetTutorialReminder(ctx, storage.SetTutorialReminderParams{ObjectID: s.selected.ObjectID, OwnerName: s.user, Stage: stage})
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("tutorial reminder state changed")
	}
	return nil
}

func (s *play) itemObject(id int32) int32 {
	for _, i := range s.bag() {
		if i.ItemID == id {
			return i.ObjectID
		}
	}
	return 0
}
