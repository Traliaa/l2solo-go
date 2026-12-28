//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"l2solo/internal/storage"
)

// The owner loop stops on a failed write. Do not retry an ambiguous commit:
// the next world loads authoritative balances and inventory from PostgreSQL.
func pulseTransaction(ctx context.Context, g *Game, write func(*storage.Queries, context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := g.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = write(g.q.WithTx(tx), ctx); err != nil {
		return err
	}
	return tx.Commit()
}

func (b *pulseWrites) settleKills(cause error) error {
	var result error
	for _, k := range b.kills {
		if err := k.settle(cause); err != nil && cause == nil {
			result = errors.Join(result, err)
		}
	}
	clear(b.kills)
	b.kills = b.kills[:0]
	if cause != nil {
		return cause
	}
	return result
}

func (b *pulseWrites) flushRewards(ctx context.Context, g *Game) error {
	if len(b.kills) == 0 {
		return nil
	}
	// UPDATE ... FROM must see exactly one input row per recipient, including
	// multiple kills by one character in a single pulse.
	actors := make(map[int32]*participant)
	gains := make(map[int32]storage.AwardInterludeParams)
	for _, k := range b.kills {
		for _, r := range k.shares {
			id := r.a.id
			a := gains[id]
			if (actors[id] != nil && actors[id] != r.a) || r.xp < 0 || r.sp < 0 || r.xp > math.MaxInt64-a.GainXp || r.sp > math.MaxInt32-a.GainSp {
				return b.settleKills(errors.New("inconsistent reward shares"))
			}
			actors[id] = r.a
			a.ObjectID, a.OwnerName = id, r.a.owner
			a.GainXp += r.xp
			a.GainSp += r.sp
			gains[id] = a
		}
	}
	entries := make([]storage.AwardInterludeParams, 0, len(gains))
	for _, a := range gains {
		entries = append(entries, a)
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return b.settleKills(err)
	}
	var rows []storage.AwardInterludeBatchRow
	err = pulseTransaction(ctx, g, func(q *storage.Queries, ctx context.Context) error {
		var e error
		rows, e = q.AwardInterludeBatch(ctx, data)
		if e != nil {
			return e
		}
		if len(rows) != len(entries) {
			return errors.New("reward recipient changed")
		}
		return nil
	})
	if err == nil {
		for _, r := range rows {
			actors[r.ObjectID].publishAward(storage.AwardInterludeRow{Xp: r.Xp, Sp: r.Sp})
		}
	}
	return b.settleKills(err)
}

func (b *pulseWrites) clearPotions() {
	clear(b.potions)
	b.potions = b.potions[:0]
}
func (b *pulseWrites) flushPotions(ctx context.Context, g *Game) error {
	if len(b.potions) == 0 {
		return nil
	}
	defer b.clearPotions()
	entries := make([]storage.ConsumeInterludePotionParams, 0, len(b.potions))
	seen := make(map[int32]bool, len(b.potions))
	last := 0
	for _, p := range b.potions {
		id := p.s.selected.ObjectID
		if seen[id] || p.item.Quantity < 1 || p.item.ItemID != 1060 {
			return errors.New("invalid or duplicate potion debit")
		}
		seen[id] = true
		if p.item.Quantity == 1 {
			last++
		}
		entries = append(entries, storage.ConsumeInterludePotionParams{OwnerName: p.s.user, CharacterID: id, ObjectID: p.item.ObjectID, Quantity: p.item.Quantity})
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	err = pulseTransaction(ctx, g, func(q *storage.Queries, ctx context.Context) error {
		if last < len(entries) {
			count, e := q.ConsumeInterludePotions(ctx, data)
			if e != nil {
				return e
			}
			if count != int64(len(entries)-last) {
				return errors.New("potion stack changed")
			}
		}
		if last > 0 {
			count, e := q.FinishInterludePotions(ctx, data)
			if e != nil {
				return e
			}
			if count != int64(last) {
				return errors.New("last potion changed")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	var result error
	for _, p := range b.potions {
		if e := p.s.applyPotion(p.item, p.at); e != nil {
			result = errors.Join(result, e)
		}
	}
	return result
}
