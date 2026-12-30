package interlude

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"l2solo/internal/storage"
)

// One inbox per active Q00631 attempt. Only the owner touches its journal,
// inventory and database. A stale sender cannot reach a new quest or login.
type meatInbox struct {
	mu      sync.Mutex
	pending []meatKill
	// Only the recipient session reads or updates failure state.
	failed       bool
	resume, warn time.Time
}
type meatKill struct {
	mob   int32
	group *lootCursor
}

func (s *play) publishMeatQuest() {
	if s.actor == nil {
		return
	}
	if s.journal[631] != 1 {
		s.actor.meat.Store(nil)
	} else if s.actor.meat.Load() == nil {
		s.actor.meat.Store(&meatInbox{})
	}
}

// Quest.getRandomPartyMemberState(player, 1, 3, npc) checks distance
// only after the weighted draw. An out-of-range winner is not replaced.
func (s *play) meatRecipient(n *npc) (*participant, *meatInbox) {
	type candidate struct {
		member *participant
		inbox  *meatInbox
	}
	a := s.actor
	if a == nil {
		return nil, nil
	}
	r := a.roster()
	chosen := candidate{}
	if s.journal[631] == 1 {
		chosen.member = a
	}
	if r != nil {
		var pool []candidate
		if chosen.member != nil {
			pool = append(pool, chosen, chosen, chosen)
		}
		for _, m := range r.members {
			if m == a {
				continue
			}
			if q := m.meat.Load(); q != nil {
				pool = append(pool, candidate{m, q})
			}
		}
		if len(pool) == 0 {
			return nil, nil
		}
		chosen = pool[s.pathRoll(len(pool))]
	}
	m := chosen.member
	if m == nil {
		return nil, nil
	}
	var at point
	var radius float64
	if m == a {
		at = position(s.selected)
		radius = s.game.classes[s.selected.ClassID].radius[s.selected.Sex]
	} else {
		v := m.view.Load()
		if v == nil || m.roster() != r {
			return nil, nil
		}
		at, radius = v.point, v.radius
	}
	// LocationUtil.checkIfInRange accumulates collision radii as Java ints.
	if distance3(at, n.location()) > float64(1500+int(radius)+int(n.data.Radius.Value)) {
		return nil, nil
	}
	return m, chosen.inbox
}

func (s *play) farmKill(n *npc) error {
	r := s.actor.roster()
	m, q := s.meatRecipient(n)
	if m == nil {
		return nil
	}
	if m == s.actor {
		return s.runDwarf(&dwarfStep{q: 631, n: n.data.ID, action: "kill"})
	}
	if r == nil || m.roster() != r || s.actor.roster() != r {
		return nil
	}
	q.mu.Lock()
	q.pending = append(q.pending, meatKill{n.data.ID, r.cursor})
	q.mu.Unlock()
	return nil
}

// Detach before SQL or network I/O; newly arriving kills stay in the inbox.
func (q *meatInbox) take() []meatKill {
	q.mu.Lock()
	defer q.mu.Unlock()
	pending := q.pending
	q.pending = nil
	return pending
}

type meatRejection struct{ code string }

func (e *meatRejection) Error() string { return "party meat grant rolled back: " + e.code }

func (s *play) meatExchange(fn func(context.Context, *storage.Queries) error) error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	rolledBack, err := s.tryExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error { return fn(ctx, q) })
	if err != nil {
		var pg *pgconn.PgError
		if rolledBack && ctx.Err() == nil && errors.As(err, &pg) && pg != nil && (pg.SeverityUnlocalized == "ERROR" || pg.SeverityUnlocalized == "" && pg.Severity == "ERROR") {
			switch pg.Code {
			case "23502", "23503", "23505", "23514", "40001", "40P01", "55P03":
				return &meatRejection{pg.Code}
			}
		}
		return err
	}
	return s.loadBags(ctx)
}

func (s *play) receiveMeatKills(now time.Time) error {
	q := s.actor.meat.Load()
	if q == nil || now.Before(q.resume) {
		return nil
	}
	pending := q.take()
	for i, kill := range pending {
		if s.actor.meat.Load() != q || !s.ownsCharacter() {
			break
		}
		if r := s.actor.roster(); r == nil || r.cursor != kill.group {
			continue
		}
		if err := s.runDwarfWith(&dwarfStep{q: 631, n: kill.mob, action: "kill"}, s.meatExchange); err != nil {
			// This kill may already have committed. Restore only unstarted
			// kills ahead of arrivals during I/O, in the same quest attempt.
			if tail := pending[i+1:]; len(tail) != 0 {
				q.mu.Lock()
				q.pending = append(tail, q.pending...)
				q.mu.Unlock()
			}
			var rejected *meatRejection
			if !errors.As(err, &rejected) {
				return err
			}
			if canceled := s.ctx.Err(); canceled != nil {
				return canceled
			}
			// Give the next event one immediate chance on the next tick.
			// A repeated failure must not hammer the database or the log.
			if q.failed {
				q.resume = now.Add(time.Second)
			}
			q.failed = true
			if !now.Before(q.warn) {
				slog.Warn("CT0 party quest 631 grant rolled back", "sqlstate", rejected.code)
				q.warn = now.Add(30 * time.Second)
			}
			return nil
		}
		q.failed = false
	}
	return nil
}
