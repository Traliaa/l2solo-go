package interlude

import (
	"maps"
	"os"
	"time"
)

const bartzPromiseFlag = "L2SOLO_BARTZ_PROMISE"

// CircleClan.reserved only restricts automated recruitment. CT0 binds a
// volunteer's reply to the two live sessions, never to an account or clan slot.
type bartzGuildPromise struct {
	volunteer, requester *participant
	until                time.Time
}

func (g *Game) bartzPromiseEnabled() bool {
	return g != nil && g.server.ID == 1 && os.Getenv(bartzPromiseFlag) == "1"
}

func (p bartzGuildPromise) activeLocked(g *Game, now time.Time) bool {
	v, h := p.volunteer, p.requester
	return now.Before(p.until) && g.chat[v] != nil && g.chat[h] != nil &&
		v.here.Load() != nil && h.here.Load() != nil && v.worldHunter && v.mapBot &&
		v.clan.id == 0 && !v.clan.leader && !h.worldHunter && !h.mapBot &&
		h.clan.leader && h.clan.id == h.id
}

func (g *Game) cleanGuildPromisesLocked(now time.Time) {
	maps.DeleteFunc(g.guildPromises, func(_ int32, p bartzGuildPromise) bool { return !p.activeLocked(g, now) })
}

func (g *Game) promiseGuildHelpLocked(v, h *participant, now time.Time) {
	if !g.bartzPromiseEnabled() || g.guildPromisedLocked(v, now) {
		return
	}
	if g.guildPromises == nil {
		g.guildPromises = make(map[int32]bartzGuildPromise)
	}
	g.guildPromises[v.id] = bartzGuildPromise{volunteer: v, requester: h, until: now.Add(time.Minute)}
}

func (g *Game) guildPromised(v *participant, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.guildPromisedLocked(v, now)
}

func (g *Game) guildPromisedLocked(v *participant, now time.Time) bool {
	p, ok := g.guildPromises[v.id]
	if !ok {
		return false
	}
	if !p.activeLocked(g, now) {
		delete(g.guildPromises, v.id)
		return false
	}
	return p.volunteer == v && g.bartzPromiseEnabled()
}
