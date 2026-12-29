package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	q404 "l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

type characterKey struct {
	owner string
	id    int32
}

type savedQuest struct {
	q404.State
	class int32
	xp    int64
	sp    int32
}

func (c characterKey) read(ctx context.Context, tx *sql.Tx) (savedQuest, error) {
	var s savedQuest
	err := c.lockPath(ctx, tx, 404, q404.FirstItem, &s.Stage, s.Items[:], &s.class, &s.xp, &s.sp, nil, nil)
	return s, err
}

func questItemIndex(q, first, id int32) int32 {
	if ids := elvenItems[q]; ids != nil {
		return int32(slices.Index(ids, id))
	}
	return id - first
}
func questItemIDs(q, first int32, count int) []int32 {
	if ids := elvenItems[q]; ids != nil {
		return ids
	}
	ids := make([]int32, count)
	for i := range ids {
		ids[i] = first + int32(i)
	}
	return ids
}

// Always lock the owner first so a waiter sees committed item counts,
// including changes which leave the journal stage unchanged.
func (c characterKey) lockPath(ctx context.Context, tx *sql.Tx, quest, first int32, stage *int32, items []int32, class *int32, xp *int64, sp *int32, hand, counter *int32) error {
	err := tx.QueryRowContext(ctx, `SELECT class_id,xp,sp FROM interlude_characters
 WHERE object_id=$1 AND owner_name=$2 FOR UPDATE`, c.id, c.owner).Scan(class, xp, sp)
	if err != nil {
		return err
	}
	if counter == nil {
		counter = new(int32)
	}
	err = tx.QueryRowContext(ctx, `SELECT stage,path_counter FROM interlude_quests
 WHERE character_id=$1 AND quest_id=$2 FOR UPDATE`, c.id, quest).Scan(stage, counter)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT item_id,quantity,equipped_slot FROM interlude_items
 WHERE character_id=$1 AND item_id = ANY($2::integer[]) ORDER BY object_id FOR UPDATE`, c.id, questItemIDs(quest, first, len(items)))
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, n, slot int32
		if err := rows.Scan(&id, &n, &slot); err != nil {
			return err
		}
		if slot == 7 && hand != nil && pathWeapon(id) && n == 1 {
			*hand = id
		} else if slot != -1 {
			return fmt.Errorf("unexpected quest equipment %d", id)
		}
		idx := questItemIndex(quest, first, id)
		if items[idx] != 0 {
			return fmt.Errorf("unexpected quest item stack %d", id)
		}
		items[idx] = n
	}
	return rows.Err()
}

func (c characterKey) applyWizard(ctx context.Context, db *sql.DB, expected q404.State, event q404.Event, level19XP int64) (bool, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	saved, err := c.read(ctx, tx)
	if err != nil {
		return false, err
	}
	if saved.class != 10 && event.Kind != q404.Abandon || saved.State != expected {
		return false, nil
	}
	event.Class, event.Level = saved.class, 0
	if saved.xp >= level19XP {
		event.Level = 19
	}
	next, reward := saved.Advance(event)
	if next == expected {
		return false, nil
	}
	return c.commitPath(ctx, tx, 404, q404.FirstItem, expected.Stage, next.Stage, expected.Items[:], next.Items[:], reward.XP, reward.SP)
}

func (c characterKey) commitPath(ctx context.Context, tx *sql.Tx, quest, first, stage, nextStage int32, before, after []int32, xp int64, sp int32) (bool, error) {
	q := storage.New(tx)
	var changed int64
	var err error
	if stage == 0 {
		changed, err = q.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: c.owner, ObjectID: c.id, QuestID: quest})
	} else {
		// Stage 0 is the existing inactive, restartable journal representation.
		changed, err = q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: c.owner, ObjectID: c.id, QuestID: quest, PreviousStage: stage, NextStage: nextStage})
	}
	if err != nil {
		return false, err
	}
	if changed != 1 {
		return false, errors.New("stale quest stage")
	}
	ids := questItemIDs(quest, first, len(after))
	for i, n := range after {
		old := before[i]
		if n == old {
			continue
		}
		id := ids[i]
		if old == 0 {
			_, err = q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{ObjectID: c.id, OwnerName: c.owner, TemplateID: id, Amount: n})
			if err != nil {
				return false, err
			}
			continue
		}
		// Preserve the object ID of an existing stack, including the first pebble.
		var result sql.Result
		if n == 0 {
			result, err = tx.ExecContext(ctx, `DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2 AND quantity=$3 AND equipped_slot=-1`, c.id, id, old)
		} else {
			result, err = tx.ExecContext(ctx, `UPDATE interlude_items SET quantity=$4 WHERE character_id=$1 AND item_id=$2 AND quantity=$3 AND equipped_slot=-1`, c.id, id, old, n)
		}
		if err != nil {
			return false, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		if count != 1 {
			return false, fmt.Errorf("stale quest item %d", id)
		}
	}
	if xp != 0 || sp != 0 {
		_, err = q.GrantExperience(ctx, storage.AwardInterludeParams{ObjectID: c.id, OwnerName: c.owner, GainXp: xp, GainSp: sp})
		if err != nil {
			return false, fmt.Errorf("quest payout: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
