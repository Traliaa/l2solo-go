package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

// Called before accepting sessions. An expired deadline stays in PostgreSQL
// until the next successful kill replaces it atomically with the new one.
func (p *gamePack) restoreRaids(ctx context.Context, q *storage.Queries, now time.Time) error {
	for _, n := range p.mobiles {
		if n.raid == nil || n != n.raid.boss {
			continue
		}
		ok, err := q.RaidTimerAccess(ctx)
		if err != nil || !ok.Bool {
			return errors.New("raid storage unavailable, check migration 032 and game role")
		}
		ms, err := q.RaidDeadline(ctx, n.data.ID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		n.hp = n.maxHP
		n.magic = nil
		if ms > now.UnixMilli() {
			n.hp = 0
			n.raid.hideUntil(time.UnixMilli(ms))
		}
	}
	return nil
}
