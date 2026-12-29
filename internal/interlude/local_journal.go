//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"l2solo/internal/storage"
)

// Final recipients only. A replay never rerolls the party, awards XP,
// consumes another potion or depends on the reusable ground object ID.
type lootIntent struct {
	Ground []string `json:",omitempty"`
	Coins  []storage.PickInterludeAdenaParams
	Owners []storage.PickInterludeAdenaParams
	Goods  []goodsChange
}

// Single-node keys are full transaction IDs. Live keys span WAL timelines.
// This lock fences startup against the interval between the independent
// durable insert and the writer's UPDATE. It is local to this database.
const lootFence = `SELECT pg_advisory_xact_lock(127836, 6101)`

func (b *pickupResult) stageLoot(ctx context.Context, db *sql.DB, tx *sql.Tx) error {
	if len(b.journal.Coins)+len(b.journal.Goods) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, lootFence); err != nil {
		return err
	}
	if b.xid == "" {
		if err := tx.QueryRowContext(ctx, "SELECT pg_current_xact_id()::text").Scan(&b.xid); err != nil {
			return err
		}
	}
	payload, err := json.Marshal(b.journal)
	if err != nil {
		return err
	}
	// A separate autocommit connection makes the plan survive rollback.
	// Never attempt COMMIT unless the durable intent is acknowledged.
	b.staged = true
	_, err = db.ExecContext(ctx, `INSERT INTO public.local_loot_journal(batch,plan) VALUES($1,$2)
 ON CONFLICT(batch) DO NOTHING`, b.xid, payload)
	if err != nil {
		return err
	}
	return markLoot(ctx, tx, b.xid)
}

func markLoot(ctx context.Context, tx *sql.Tx, id string) error {
	res, err := tx.ExecContext(ctx, `UPDATE public.local_loot_journal SET delivered_at=clock_timestamp()
 WHERE batch=$1 AND delivered_at IS NULL`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("loot batch already settled or missing")
	}
	return nil
}

func (b *pickupResult) cancelLoot(ctx context.Context, db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	var id string
	return db.QueryRowContext(ctx, "DELETE FROM public.local_loot_journal WHERE batch=$1 AND delivered_at IS NULL RETURNING batch", b.xid).Scan(&id)
}

func recoverLoot(ctx context.Context, g *Game) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if g.db.Stats().MaxOpenConnections == 1 {
		return errors.New("local loot journal requires two PostgreSQL connections")
	}
	var ok bool
	if err := g.db.QueryRowContext(ctx, `SELECT inet_server_addr()='127.0.0.1'::inet AND inet_server_port()<>5432 AND EXISTS(
 SELECT 1 FROM public.player_accounts WHERE disabled AND password_hash='fixture' AND username LIKE 'localbot%')`).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("local loot recovery requires isolated fixtures")
	}
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, lootFence); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS public.local_loot_journal(
 batch text PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 plan bytea NOT NULL, delivered_at timestamptz);
 CREATE INDEX IF NOT EXISTS local_loot_open ON public.local_loot_journal(created_at,batch) WHERE delivered_at IS NULL;
 CREATE INDEX IF NOT EXISTS local_loot_completed ON public.local_loot_journal(delivered_at,batch) WHERE delivered_at IS NOT NULL`); err != nil {
		return err
	}
	for {
		var id string
		var raw []byte
		err = tx.QueryRowContext(ctx, `SELECT batch,plan FROM public.local_loot_journal WHERE delivered_at IS NULL ORDER BY created_at,batch LIMIT 1 FOR UPDATE`).Scan(&id, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		var plan lootIntent
		if err = json.Unmarshal(raw, &plan); err != nil {
			return err
		}
		if err = plan.replay(ctx, tx, g); err != nil {
			return fmt.Errorf("recover loot batch %s: %w", id, err)
		}
		if err = markLoot(ctx, tx, id); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	sweepLoot(ctx, g.db)
	return nil
}

// A pending batch can outlive the original pickup transaction. Retire
// its exact ground tokens in the same transaction as the inventory change.
func (p lootIntent) consumeGround(ctx context.Context, tx *sql.Tx) error {
	if len(p.Ground) == 0 {
		return nil
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM public.visible_loot WHERE world_name=current_schema() AND token=ANY($1::text[])", p.Ground)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != int64(len(p.Ground)) {
		return errors.New("missing or duplicate ground token in loot batch")
	}
	return nil
}

func (p lootIntent) replay(ctx context.Context, tx *sql.Tx, g *Game) error {
	if err := p.consumeGround(ctx, tx); err != nil {
		return err
	}
	owners := map[int32]string{}
	for _, list := range [][]storage.PickInterludeAdenaParams{p.Owners, p.Coins} {
		for _, o := range list {
			if o.OwnerName == "" || owners[o.ObjectID] != "" && owners[o.ObjectID] != o.OwnerName {
				return errors.New("invalid loot owner")
			}
			owners[o.ObjectID] = o.OwnerName
		}
	}
	if len(owners) == 0 || len(p.Coins)+len(p.Goods) == 0 {
		return errors.New("empty loot intent")
	}
	ids := make([]int32, 0, len(owners))
	for id := range owners {
		ids = append(ids, id)
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.object_id,c.owner_name FROM interlude_characters c
 JOIN player_accounts a ON c.owner_name=a.username WHERE c.object_id=ANY($1)
 AND a.disabled AND a.password_hash='fixture' AND a.username LIKE 'localbot%' ORDER BY c.object_id FOR UPDATE OF c`, ids)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var id int32
		var user string
		if err = rows.Scan(&id, &user); err != nil {
			return err
		}
		if user != owners[id] {
			return errors.New("changed loot owner")
		}
		count++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if count != len(ids) {
		return errors.New("missing loot owner")
	}
	if len(p.Coins) > 0 {
		data, e := json.Marshal(p.Coins)
		if e != nil {
			return e
		}
		coins, e := g.q.WithTx(tx).PickInterludeAdenaBatch(ctx, data)
		if e != nil {
			return e
		}
		if len(coins) != len(p.Coins) {
			return errors.New("missing coin recipient")
		}
	}
	if len(p.Goods) > 0 {
		for _, v := range p.Goods {
			d, ok := g.defs[v.Item]
			if !ok || v.Item == 57 || owners[v.Owner] == "" || v.After <= v.Before || v.Before < 0 || (!d.stackable && (v.After != 1 || v.Object != 0)) {
				return errors.New("invalid journal item")
			}
		}
		var result pickupResult
		if err = result.applyGoods(ctx, tx, p.Goods); err != nil {
			return err
		}
	}
	var over bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM interlude_items WHERE character_id=ANY($1) GROUP BY character_id HAVING count(*)>100)`, ids).Scan(&over); err != nil {
		return err
	}
	if over {
		return errors.New("loot recovery needs inventory space")
	}
	return nil
}

// Bound work per sweep. At ten pulses per second there are at most 600
// new batches per minute. Age from delivery, never from intent creation.
const lootSweepBatch = 1000

func sweepLoot(ctx context.Context, db *sql.DB) {
	limit, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := db.ExecContext(limit, `WITH expired AS (
 SELECT batch FROM public.local_loot_journal
 WHERE delivered_at IS NOT NULL AND delivered_at < statement_timestamp()-interval '24 hours'
 ORDER BY delivered_at,batch LIMIT $1 FOR UPDATE SKIP LOCKED)
 DELETE FROM public.local_loot_journal j USING expired e
 WHERE j.batch=e.batch AND j.delivered_at IS NOT NULL`, lootSweepBatch)
	if err != nil && ctx.Err() == nil {
		slog.Warn("local loot cleanup failed", "error", err)
	}
}

// Keep cleanup off the game loop and join it before closing sessions.
func startLootSweeper(parent context.Context, db *sql.DB, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sweepLoot(ctx, db)
			}
		}
	}()
	return func() { cancel(); <-done }
}
