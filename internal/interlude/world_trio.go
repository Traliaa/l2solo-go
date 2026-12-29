package interlude

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"time"
)

// An operator must provision the three identities separately. A restored
// test profile or an enabled secondary world must never suffice for entry.
func (g *Game) trioEnabled() bool {
	return g.server.ID == 1 && g.db != nil && g.geo != nil && os.Getenv("L2SOLO_WORLD_ONE_TRIO") == "1"
}

type trioID struct {
	user, name string
	id         int32
}
type trioSink struct{ net.Conn }

func (trioSink) Write(b []byte) (int, error) { return len(b), nil }

type worldTrio struct {
	g       *Game
	conn    *sql.Conn
	ids     [3]trioID
	members []*play
	focus   *npc
	rev     int64
}

func (g *Game) runTrio(ctx context.Context) {
	if !g.trioEnabled() {
		return
	}
	for ctx.Err() == nil {
		t := worldTrio{g: g}
		err := t.run(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("world one trio paused", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
	}
}

func (t *worldTrio) run(ctx context.Context) error {
	q, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := t.g.db.Conn(q)
	if err != nil {
		return err
	}
	t.conn = conn
	// Discard the dedicated backend even if acquiring the session lock had
	// an uncertain outcome. A pooled connection must never retain this lock.
	defer func() { _ = conn.Raw(func(any) error { return driver.ErrBadConn }); _ = conn.Close() }()
	var ok bool
	if err = conn.QueryRowContext(q, `SELECT current_schema()='public' AND NOT pg_is_in_recovery() AND pg_try_advisory_lock(127836,7777)`).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("trio requires exclusive ownership in public")
	}
	cancel()
	defer func() {
		if e := t.close(); e != nil {
			slog.Warn("trio save failed", "error", e)
		}
		_ = t.report(context.WithoutCancel(ctx), "off")
	}()
	if err = t.refresh(ctx); err != nil {
		return err
	}
	poll := time.NewTicker(2 * time.Second)
	tick := time.NewTicker(200 * time.Millisecond)
	defer poll.Stop()
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-poll.C:
			if err = t.refresh(ctx); err != nil {
				return err
			}
		case now := <-tick.C:
			if len(t.members) > 0 {
				if err = t.pulse(now); err != nil {
					return err
				}
			}
		}
	}
}

func (t *worldTrio) report(ctx context.Context, state string) error {
	q, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	result, err := t.conn.ExecContext(q, `UPDATE public.local_bot_runtime SET revision=$1,active=$2,state=$3,seen=now() WHERE world=1`, t.rev, len(t.members), state)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("trio heartbeat unavailable")
	}
	return nil
}

func (t *worldTrio) refresh(ctx context.Context) error {
	q, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var enabled bool
	if err := t.conn.QueryRowContext(q, `SELECT revision,coalesce(settings->>'BotPopulation.enabled'='true' AND settings->>'BotPopulation.maxPlayingPopulation'='3',false) FROM public.bot_profile WHERE server_id=1 AND current_schema()='public' AND NOT pg_is_in_recovery()`).Scan(&t.rev, &enabled); err != nil {
		return err
	}
	if !enabled {
		if err := t.close(); err != nil {
			return err
		}
		return t.report(ctx, "off")
	}
	rows, err := t.conn.QueryContext(q, `SELECT slot,username,actor,name FROM public.world_one_trio_ready ORDER BY slot`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var ids [3]trioID
	count := 0
	for rows.Next() {
		var slot int
		var id trioID
		if err = rows.Scan(&slot, &id.user, &id.id, &id.name); err != nil {
			return err
		}
		if count >= 3 || slot != count+1 || id.user != fmt.Sprintf("world1_trio_%d", slot) || id.id <= 0 {
			return errors.New("unexpected trio identity")
		}
		ids[count] = id
		count++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if count != 3 || len(t.members) > 0 && ids != t.ids {
		return errors.New("trio roster unavailable or changed")
	}
	if len(t.members) == 0 {
		t.ids = ids
		if err = t.open(ctx); err != nil {
			return err
		}
	}
	return t.report(ctx, "running")
}

func (t *worldTrio) open(ctx context.Context) error {
	g := t.g
	g.mu.Lock()
	for _, id := range t.ids {
		if _, pending := g.pending[id.user]; pending || g.active[id.user] {
			g.mu.Unlock()
			return errors.New("trio account busy")
		}
	}
	for _, id := range t.ids {
		g.active[id.user] = true
		t.members = append(t.members, &play{ctx: ctx, game: g, user: id.user, worldBot: true, stream: &stream{Conn: trioSink{}}})
	}
	g.mu.Unlock()
	for i, s := range t.members {
		if err := s.list(ctx); err != nil {
			return err
		}
		id := t.ids[i]
		if len(s.chars) != 1 || s.chars[0].ObjectID != id.id || s.chars[0].OwnerName != id.user || s.chars[0].Name != id.name || s.chars[0].ClassID != 0 {
			return errors.New("trio character mismatch")
		}
		for _, msg := range []packet{packet{13}.ints(0), {3}} {
			if err := s.process(ctx, msg); err != nil {
				return err
			}
		}
		if !s.ownsCharacter() {
			return errors.New("trio admission failed")
		}
		s.publishPeer()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	lead := t.members[0].actor
	for _, s := range t.members[1:] {
		a := s.actor
		now := time.Now()
		if !g.partyRequestLocked(lead, packet{0x29}.text(a.name).ints(3), now) || a.invite == nil || a.invite.leader != lead || !g.partyRequestLocked(a, packet{0x2a}.ints(1), now) || a.roster() == nil || a.roster() != lead.roster() {
			return errors.New("trio party unavailable")
		}
	}
	return nil
}

func (t *worldTrio) close() error {
	var result error
	for _, s := range t.members {
		if s.selected != nil && s.inside {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), 3*time.Second)
			result = errors.Join(result, s.saveSkillState(ctx, time.Now()))
			cancel()
		}
		s.leave()
		if s.selected != nil {
			result = errors.Join(result, s.savePosition(s.ctx))
		}
	}
	t.g.mu.Lock()
	for _, s := range t.members {
		delete(t.g.active, s.user)
	}
	t.g.mu.Unlock()
	t.members = nil
	t.focus = nil
	return result
}
