package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

const clanSiegeWindowFlag = "L2SOLO_BARTZ_CLAN_SIEGE_WINDOW"

type clanSiegeReader interface {
	CastleStatus(context.Context, int32) (storage.InterludeCastle, error)
	SiegeClans(context.Context, storage.SiegeClansParams) ([]storage.SiegeClansRow, error)
}

// GuildSiege.castle/window adapted to CT0 Gludio. The expedition's
// transaction only reads the event. refreshCastle owns the siege clock.
func checkClanSiegeWindow(ctx context.Context, q clanSiegeReader, leader int32, now time.Time) error {
	castle, err := q.CastleStatus(ctx, 1)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	start := castle.StartAt
	if now.Before(start.Add(-10*time.Minute)) || !now.Before(start.Add(2*time.Hour)) {
		return nil
	}
	if castle.Lord.Valid && castle.Lord.Int32 == leader {
		return errRefused
	}
	// SiegeClans restricts both sides to approved registrations on this date.
	sides, err := q.SiegeClans(ctx, storage.SiegeClansParams{Castle: 1, StartAt: start})
	if err != nil {
		return err
	}
	for _, side := range sides {
		if side.Clan == leader {
			return errRefused
		}
	}
	return nil
}
