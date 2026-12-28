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
func pulseTransaction(ctx context.Context, g *Game, timeout time.Duration, write func(*storage.Queries, context.Context) error) error {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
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

// Send all local economic changes in one transaction per pulse. Keep the
// results private until commit, including drops created by kill settlement.
func (b *pulseWrites) flush(ctx context.Context, g *Game, timeout time.Duration) error {
	if len(b.kills)+len(b.potions)+len(b.pickups) == 0 {
		return nil
	}
	defer b.clearPotions()
	var awards []storage.AwardInterludeBatchRow
	var pickups []storage.InterludeItem
	actors := make(map[int32]*participant)
	err := pulseTransaction(ctx, g, timeout, func(q *storage.Queries, ctx context.Context) error {
		var err error
		if awards, err = b.writeRewards(ctx, q, actors); err != nil {
			return err
		}
		if err = b.writePotions(ctx, q); err != nil {
			return err
		}
		pickups, err = b.writePickups(ctx, q)
		return err
	})
	if err != nil {
		b.finishPickups(g, nil)
		return b.settleKills(err)
	}
	for _, r := range awards {
		actors[r.ObjectID].publishAward(storage.AwardInterludeRow{Xp: r.Xp, Sp: r.Sp})
	}
	// Applying the potion may shrink the bag. Append picked items only
	// after consuming all debited stacks.
	result := b.settleKills(nil)
	for _, p := range b.potions {
		if e := p.s.applyPotion(p.item, p.at); e != nil {
			result = errors.Join(result, e)
		}
	}
	b.finishPickups(g, pickups)
	return result
}
func (b *pulseWrites) writeRewards(ctx context.Context, q *storage.Queries, actors map[int32]*participant) ([]storage.AwardInterludeBatchRow, error) {
	if len(b.kills) == 0 {
		return nil, nil
	}
	// UPDATE ... FROM must see exactly one input row per recipient, including
	// multiple kills by one character in a single pulse.
	gains := make(map[int32]storage.AwardInterludeParams)
	for _, k := range b.kills {
		for _, r := range k.shares {
			id := r.a.id
			a := gains[id]
			if (actors[id] != nil && actors[id] != r.a) || r.xp < 0 || r.sp < 0 || r.xp > math.MaxInt64-a.GainXp || r.sp > math.MaxInt32-a.GainSp {
				return nil, errors.New("inconsistent reward shares")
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
		return nil, err
	}
	rows, err := q.AwardInterludeBatch(ctx, data)
	if err == nil && len(rows) != len(entries) {
		return nil, errors.New("reward recipient changed")
	}
	return rows, err
}

func (b *pulseWrites) clearPotions() {
	clear(b.potions)
	b.potions = b.potions[:0]
}
func (b *pulseWrites) writePotions(ctx context.Context, q *storage.Queries) error {
	if len(b.potions) == 0 {
		return nil
	}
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
}
