package interlude

import (
	"context"
	"os"
	"time"

	"l2solo/internal/storage"
)

const aidMemoryFlag = "L2SOLO_BARTZ_AID_MEMORY"
const aidMemoryTTL = 90 * 24 * time.Hour

func (g *Game) aidMemoryEnabled() bool {
	return g.witnessEnabled() && os.Getenv(aidMemoryFlag) == "1"
}

// A snapshot belongs to exactly one participant. Database IDs are used
// only to find the direct witness after that hunter also reconnects.
type aidSnapshot struct {
	actor *participant
	asOf  time.Time
	links map[int32]officerLink
}

func (m *aidSnapshot) link(h *participant, id int32, now time.Time) officerLink {
	if m == nil || m.actor != h {
		return officerLink{}
	}
	l := m.links[id]
	if l.help.IsZero() || now.Before(l.help) || now.Sub(l.help) >= aidMemoryTTL {
		return officerLink{}
	}
	return l
}

func readAid(ctx context.Context, q *storage.Queries, h *participant, now time.Time) *aidSnapshot {
	rows, err := q.LoadBotAid(ctx, storage.LoadBotAidParams{Helper: h.id, PlayerOwner: h.owner, AsOf: now})
	if err != nil || len(rows) > 32 {
		return nil
	}
	m := &aidSnapshot{actor: h, asOf: now, links: make(map[int32]officerLink, len(rows))}
	for _, r := range rows {
		if r.World != 1 || r.Helper != h.id || r.Witness <= 0 || r.Witness == h.id || r.Aids <= 0 || r.Trust < 3 || r.Trust > 100 || r.HelpedAt.After(now) || now.Sub(r.HelpedAt) >= aidMemoryTTL {
			continue
		}
		m.links[r.Witness] = officerLink{trust: int(r.Trust), aids: int(r.Aids), last: r.HelpedAt, help: r.HelpedAt}
	}
	return m
}

// Run before publishing the new participant to Game.chat. The owning
// session cannot receive an older load after its first in-world action.
func (s *play) loadAidBeforeChat() {
	g, h := s.game, s.actor
	if s.worldBot || s.localMapBot || s.qaPilot || !g.aidMemoryEnabled() || g.q == nil || s.ctx == nil || h == nil || h.mapBot || h.id <= 0 || h.owner == "" || h.owner != s.user {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 500*time.Millisecond)
	defer cancel()
	m := readAid(ctx, g.q, h, time.Now())
	if m != nil && h == s.actor && ctx.Err() == nil {
		h.standing = &bartzStanding{saved: m}
	}
}

// Only called for a confirmed human-to-bot heal or recharge. Serialize
// updates for the same helper, including trimming, across game instances.
func (s *play) saveAid(h, b *participant, cast time.Time, points int) *aidSnapshot {
	g := s.game
	if !g.aidMemoryEnabled() || g.db == nil || s.ctx == nil || h == nil || b == nil || h.mapBot || !b.mapBot || h.id <= 0 || b.id <= 0 || h.id == b.id || h.owner == "" || b.owner == "" || h.owner == b.owner || cast.UnixNano() <= 0 || points != 3 && points != 5 {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 500*time.Millisecond)
	defer cancel()
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return nil
	}
	defer func() { _ = tx.Rollback() }()
	q := storage.New(tx)
	now, err := q.LockBotAid(ctx, storage.LockBotAidParams{Witness: b.id, Helper: h.id, PlayerOwner: h.owner, BotOwner: b.owner})
	if err != nil {
		return nil
	}
	m := readAid(ctx, q, h, now)
	if m == nil {
		return nil
	}
	l := m.link(h, b.id, now)
	if !l.aid(now, points) {
		return nil
	}
	n, err := q.SaveBotAid(ctx, storage.SaveBotAidParams{Helper: h.id, Witness: b.id, Trust: int32(l.trust), Aids: int32(min(1000000, l.aids)), HelpedAt: now, CastNs: cast.UnixNano()})
	if err != nil || n != 1 {
		return nil
	}
	if q.TrimBotAid(ctx, storage.TrimBotAidParams{Helper: h.id, AsOf: now}) != nil {
		return nil
	}
	updated := readAid(ctx, q, h, now)
	if updated == nil || updated.links[b.id].aids == 0 || tx.Commit() != nil {
		return nil
	}
	return updated
}

// Game.mu is held only during publication. A stale completion must not
// change either session, acknowledge to a replacement, or create a rumor.
func (s *play) installAidLocked(m *aidSnapshot, b *participant, r *partyRoster) bool {
	if m == nil || !s.game.aidMemoryEnabled() || b == nil || b != s.actor || s.inbox == nil || s.game.chat[b] != s.inbox || b.here.Load() == nil || b.roster() != r {
		return false
	}
	h := m.actor
	if h == nil || s.game.chat[h] == nil || h.here.Load() == nil || h.roster() != r || r == nil || !r.contains(h.id) || !r.contains(b.id) {
		return false
	}
	if h.standing == nil {
		h.standing = &bartzStanding{}
	}
	if old := h.standing.saved; old != nil && old.asOf.After(m.asOf) {
		return false
	}
	h.standing.saved = m
	return true
}
