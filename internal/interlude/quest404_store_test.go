package interlude

// PostgreSQL prototype only. No live quest handler or schema changes.
import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	q404 "l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

// Test fixture threshold from the operator's 0.1.27 experience table.
// Live integration must use the active server curve.
const level19XP = 675590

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

// Lock the owner row first. Under READ COMMITTED, subsequent statements
// see the previous writer's committed quest and item rows after any wait.
func (c characterKey) read(ctx context.Context, tx *sql.Tx) (savedQuest, error) {
	var s savedQuest
	err := tx.QueryRowContext(ctx, `SELECT class_id,xp,sp FROM interlude_characters
 WHERE object_id=$1 AND owner_name=$2 FOR UPDATE`, c.id, c.owner).Scan(&s.class, &s.xp, &s.sp)
	if err != nil {
		return s, err
	}
	err = tx.QueryRowContext(ctx, `SELECT stage FROM interlude_quests
 WHERE character_id=$1 AND quest_id=404 FOR UPDATE`, c.id).Scan(&s.Stage)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return s, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT item_id,quantity,equipped_slot FROM interlude_items
 WHERE character_id=$1 AND item_id BETWEEN $2 AND $3 ORDER BY object_id FOR UPDATE`, c.id, q404.FirstItem, q404.Proof)
	if err != nil {
		return s, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, n, slot int32
		if err := rows.Scan(&id, &n, &slot); err != nil {
			return s, err
		}
		if slot != -1 || s.Items[id-q404.FirstItem] != 0 {
			return s, fmt.Errorf("unexpected quest item stack %d", id)
		}
		s.Items[id-q404.FirstItem] = n
	}
	return s, rows.Err()
}

func (c characterKey) apply(ctx context.Context, db *sql.DB, expected q404.State, event q404.Event) (bool, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	saved, err := c.read(ctx, tx)
	if err != nil {
		return false, err
	}
	if saved.State != expected {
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
	q := storage.New(tx)
	var changed int64
	if expected.Stage == 0 {
		changed, err = q.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: c.owner, ObjectID: c.id, QuestID: 404})
	} else {
		// Stage 0 is the existing inactive, restartable journal representation.
		changed, err = q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: c.owner, ObjectID: c.id, QuestID: 404, PreviousStage: expected.Stage, NextStage: next.Stage})
	}
	if err != nil {
		return false, err
	}
	if changed != 1 {
		return false, errors.New("stale quest stage")
	}
	for i, n := range next.Items {
		old := expected.Items[i]
		if n == old {
			continue
		}
		id := int32(q404.FirstItem + i)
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
	if reward != (q404.Reward{}) {
		_, err = q.AwardInterlude(ctx, storage.AwardInterludeParams{ObjectID: c.id, OwnerName: c.owner, GainXp: reward.XP, GainSp: reward.SP})
		if err != nil {
			return false, fmt.Errorf("quest payout: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
