//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql/driver"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Hold both player transactions at the same boundary. A real PostgreSQL
// COMMIT either completes before the link is cut or cannot reach the writer.
type soloBarrier struct {
	after          bool
	ready, release chan struct{}
}

func (b *soloBarrier) interrupt(tx driver.Tx) error {
	if b.after {
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	b.ready <- struct{}{}
	select {
	case <-b.release:
	case <-time.After(5 * time.Second):
		if !b.after {
			_ = tx.Rollback()
		}
		return io.ErrUnexpectedEOF
	}
	if b.after {
		return io.ErrUnexpectedEOF
	}
	return tx.Commit()
}
func verifySoloStandby(t *testing.T, ctx context.Context, port int, password string, phase int) {
	t.Helper()
	cfg, e := pgx.ParseConfig(fmt.Sprintf("postgres://solo@127.0.0.1:%d/postgres?sslmode=disable", port))
	if e != nil {
		t.Fatal(e)
	}
	cfg.Password = password
	conn, e := pgx.ConnectConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = conn.Close(ctx) }()
	var standby bool
	var open, done, coins int
	e = conn.QueryRow(ctx, `SELECT pg_is_in_recovery(),count(*) FILTER(WHERE delivered_at IS NULL),count(delivered_at),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items i JOIN interlude_characters c ON c.object_id=i.character_id WHERE c.owner_name IN ('guestone','guesttwo') AND i.item_id=57)
 FROM public.solo_pickups`).Scan(&standby, &open, &done, &coins)
	t.Logf("before promotion standby=%t pending=%d delivered=%d player_adena=%d", standby, open, done, coins)
	if e != nil || !standby || open != 2*(1-phase) || done != 4*phase || coins != 68*phase {
		t.Fatal("wrong solo outcome before promotion", e)
	}
}
