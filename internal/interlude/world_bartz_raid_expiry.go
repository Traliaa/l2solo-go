package interlude

import (
	"os"
	"slices"
	"time"
)

// EscapeRoute.expired, restricted to a walking leg. Never extend the
// existing 90-second trip deadline or issue a return-to-town command.
type raidWalkProgress struct {
	at        point
	remaining int
	last      time.Time
	repaired  bool
}

func (v *bartzTransit) checkRaidWalk(w *worldTrio) bool {
	if os.Getenv("L2SOLO_BARTZ_STALL_TIMEOUT") != "1" || os.Getenv("L2SOLO_BARTZ_RAID_TRAVEL") != "1" ||
		w.qa || w.g.server.ID != 1 || !slices.Contains(w.g.mobiles, v.boss) || v.boss.raid.boss != v.boss {
		return false
	}
	for _, seat := range v.teams {
		for _, s := range seat.party.members {
			// step has already checked raid membership and the live session.
			if s.localMapBot || s.game != w.g {
				return false
			}
		}
	}
	return true
}

// Called after the whole roster has passed ownsRaidMove. advance consumes
// a prefix of that path. Position jitter alone cannot earn more time.
func (v *bartzTransit) raidWalkExpired(now time.Time) bool {
	for s, mark := range v.progress {
		path := s.move.path
		if len(path) == 0 {
			delete(v.progress, s)
			continue
		}
		at := position(s.selected)
		if len(path) < mark.remaining && at == path[0] && at != mark.at && now.After(mark.last) {
			mark.at, mark.remaining, mark.last = at, len(path), now
			v.progress[s] = mark
		}
		limit := 16 * time.Second
		if mark.repaired {
			limit += 8 * time.Second
		}
		if now.Sub(mark.last) > limit {
			return true
		}
	}
	return false
}
