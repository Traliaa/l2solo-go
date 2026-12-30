package interlude

import (
	"fmt"
	"os"
	"time"
)

const clanStatusFlag = "L2SOLO_BARTZ_CLAN_STATUS"

func (g *Game) bartzClanStatusEnabled() bool {
	return g.bartzClanEnabled() && os.Getenv(clanStatusFlag) == "1"
}

// GuildLife.status uses activity across the clan, not the requesting
// player's invitation range or level. No database or pathfinding under
// Game.mu. Only count live sessions in the existing clan chat snapshot.
type bartzClanStatus struct {
	seen                         map[int32]bool
	bots, grouped, trading, free int
}

func (c *bartzClanStatus) observe(a *participant, v *peerView, now time.Time) bool {
	if a.id <= 0 || v == nil || a.mapBot != a.worldHunter || c.seen[a.id] {
		return false
	}
	if c.seen == nil {
		c.seen = make(map[int32]bool)
	}
	c.seen[a.id] = true
	if !a.worldHunter {
		return true
	}
	c.bots++
	grouped := a.roster() != nil
	trading := v.store != nil || v.shop != nil || a.deal != nil
	if grouped {
		c.grouped++
	}
	if trading {
		c.trading++
	}
	// GuildCall.free restricted to state that CT0 publishes to other sessions.
	// Party membership and trade are independent. Neither can count as free.
	if !grouped && !trading && !v.dead && !v.moving && v.monsterTarget == nil && v.assistTarget == nil &&
		a.match.Load() == nil && !a.inRoom.Load() && !a.pendingInvite.Load() && (a.invite == nil || !now.Before(a.invite.until)) &&
		!now.Before(a.clanInvite.until) && a.offenseUntil.Load() <= now.UnixNano() {
		c.free++
	}
	return true
}

func (c *bartzClanStatus) line(online int) string {
	return fmt.Sprintf("В сети %d. Ботов %d, из них в группах %d, торгуют %d, свободны %d.", online, c.bots, c.grouped, c.trading, c.free)
}
