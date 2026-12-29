//go:build localdev && botworldtest

package interlude

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"l2solo/internal/storage"
)

// The owner holds the pulse and its allocation locks while pgx locates
// the writable node. Never infer commit from an xid on another timeline.
func livePulse(ctx context.Context, g *Game, timeout time.Duration, p *pickupResult, write func(*sql.Tx, *storage.Queries, context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	key := "live-" + rand.Text()
	settled := errors.New("pulse already delivered")
	start := time.Now()
	for attempt := 0; ; attempt++ {
		err := pulseTransaction(ctx, g, timeout, func(tx *sql.Tx, q *storage.Queries, ctx context.Context) error {
			if _, e := tx.ExecContext(ctx, lootFence); e != nil {
				return e
			}
			if attempt > 0 {
				var done bool
				if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM public.local_loot_journal WHERE batch=$1 AND delivered_at IS NOT NULL)", key).Scan(&done); e != nil {
					return e
				}
				if done {
					return settled
				}
				if !p.staged {
					p.unlock()
					*p = pickupResult{}
				}
			}
			if e := write(tx, q, ctx); e != nil {
				return e
			}
			p.xid = key
			if len(p.journal.Coins)+len(p.journal.Goods) > 0 {
				return p.stageLoot(ctx, g.db, tx)
			}
			// Kills and potion-only pulses need a commit receipt too. Never
			// create a pending, empty plan for startup recovery.
			_, e := tx.ExecContext(ctx, `INSERT INTO public.local_loot_journal(batch,plan,delivered_at) VALUES($1,'{}',clock_timestamp())`, key)
			return e
		})
		if err == nil || errors.Is(err, settled) {
			if attempt > 0 {
				slog.Info("bot pulse resumed", "retries", attempt, "already_committed", err != nil, "elapsed", time.Since(start))
			}
			return nil
		}
		if ctx.Err() != nil || !transientWorldDB(err) {
			if p.staged {
				return errors.Join(errPartyCommit, err, ctx.Err())
			}
			return errors.Join(err, ctx.Err())
		}
		if attempt == 0 {
			slog.Warn("bot pulse waiting for writable PostgreSQL")
		}
		select {
		case <-ctx.Done():
			return errors.Join(errPartyCommit, err, ctx.Err())
		case <-time.After(50 * time.Millisecond << min(attempt, 4)):
		}
	}
}
