package interlude

import (
	"context"
	"os"
	"strings"

	"l2solo/internal/storage"
)

const clanBotsOnlyFlag = "L2SOLO_BARTZ_CLAN_BOTS_ONLY"

type clanFundRosterReader interface {
	ClanRoster(context.Context, int32) ([]storage.ClanRosterRow, error)
}

// Diplomacy.botsOnly is a veto inside the existing DepositC transaction.
// warehouseOwner already holds the clan lock. The party is not the roster:
// even an absent member outside the trio may be a player.
func (f *bartzClanPledge) checkClanBotsOnly(ctx context.Context, q clanFundRosterReader, live storage.InterludeClan) error {
	g := f.leader.game
	if g.server.ID != 1 || os.Getenv(clanBotsOnlyFlag) != "1" {
		return nil
	}
	rows, err := q.ClanRoster(ctx, live.Leader)
	if err != nil {
		return err
	}
	l, d := f.leader.actor, f.donor.actor
	if live.Leader != l.id || d.id == l.id || live.Rank < 1 || live.Rank > 8 || len(rows) < 2 || len(rows) > int(clanCapacity(live.Rank)) {
		return errRefused
	}
	members := make(map[int32]string, len(rows))
	names := make(map[string]bool, len(rows))
	for _, row := range rows {
		key := strings.ToLower(row.Name)
		if row.ObjectID <= 0 || row.Name == "" || members[row.ObjectID] != "" || names[key] ||
			row.Leader != live.Leader || row.ClanName != live.Name || row.Rank != live.Rank {
			return errRefused
		}
		members[row.ObjectID] = row.Name
		names[key] = true
	}
	if members[l.id] == "" || members[d.id] == "" {
		return errRefused
	}

	// Only published chat/session fields are inspected here, never another
	// player's private play state. No SQL while holding Game.mu.
	g.mu.Lock()
	defer g.mu.Unlock()
	matched := 0
	for a, inbox := range g.chat {
		name, member := members[a.id]
		if !member {
			continue
		}
		if name == "" || name != a.name || inbox == nil || a.here.Load() == nil || !a.mapBot || !a.worldHunter ||
			a.bartzClanID() != live.Leader || a.clan.rank != live.Rank || a.clan.name != live.Name ||
			a.id == l.id && (a != l || inbox != f.leader.inbox) || a.id == d.id && (a != d || inbox != f.donor.inbox) {
			return errRefused
		}
		// Keep the key so that a second session for the same ID fails closed.
		members[a.id] = ""
		matched++
	}
	if matched != len(rows) {
		return errRefused
	}
	return nil
}
