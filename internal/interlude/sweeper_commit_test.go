package interlude

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"l2solo/internal/storage"
)

func TestSweepSettlement(t *testing.T) {
	for _, tc := range []struct {
		name, token string
		err         error
		rolledBack  bool
	}{
		{"rollback", "", pgx.ErrTxCommitRollback, true},
		{"party rollback", "", errors.Join(errPartyCommit, pgx.ErrTxCommitRollback), true},
		{"deferred constraint", "", &pgconn.PgError{Code: "23503"}, true},
		{"serialization", "token", errors.Join(errPartyCommit, &pgconn.PgError{Code: "40001"}), true},
		{"commit unknown", "", io.EOF, false},
		{"token unavailable", "token", errors.Join(errPartyCommit, io.EOF), false},
		{"unknown statement", "", &pgconn.PgError{Code: "40003"}, false},
		{"refresh failure", "token", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := peerPair(t)
			s.ctx = t.Context()
			s.mp = 9
			claim := &spoilClaim{owner: s.actor.id, busy: true}
			n := &npc{revive: time.Now().Add(time.Minute)}
			n.spoil = claim
			n.corpseToken = tc.token
			h := &impact{spell: &attackSkill{id: 42, rank: 1, cost: 3}, sweepClaim: claim}
			refreshErr := errors.New("inventory unavailable")
			refreshed := false
			err := s.settleSweep(n, claim, tc.token, h, tc.err, func() error {
				refreshed = true
				if n.spoil != nil || s.mp != 6 {
					t.Fatal("refresh before settlement")
				}
				return refreshErr
			})
			claim.busy = false
			if tc.rolledBack {
				if refreshed || err != nil || n.spoil != claim || s.mp != 9 || s.sweepWarn.IsZero() {
					t.Fatal("confirmed rollback failed", err)
				}
				peerPackets(t, s, 0x25)
				return
			}
			if tc.err == nil {
				if !refreshed || !errors.Is(err, refreshErr) {
					t.Fatal("missing refresh failure", err)
				}
			} else if refreshed || !errors.Is(err, tc.err) {
				t.Fatal("lost commit error", err)
			}
			if n.spoil != nil || s.mp != 6 {
				t.Fatal("unsafe retry or incorrect cost")
			}
			if err = s.finishSweep(n, time.Now(), h); err != nil || s.mp != 6 {
				t.Fatal("repeated payment", err, s.mp)
			}
		})
	}
}

// Only run with the disposable PostgreSQL fixture. Never equate a missing row
// or an uncommitted MVCC snapshot with proof of rollback.
func TestSweepTokenReconciliation(t *testing.T) {
	ctx, open, db, _ := quest404Database(t)
	token := rand.Text()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.ExecContext(ctx, `INSERT INTO public.spoil_corpses(token,payload,expires_at)
 VALUES ($1,'{}',clock_timestamp()+interval '1 minute')`, token)
	must(err)
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, e := db.ExecContext(cleanup, "DELETE FROM public.spoil_corpses WHERE world_name=current_schema() AND token=$1", token)
		if e != nil {
			t.Error(e)
		}
	}()
	s := play{ctx: ctx, game: &Game{db: open()}}
	if s.sweepRolledBack(token+"-missing", io.EOF) {
		t.Fatal("missing token")
	}
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	defer func() { _ = tx.Rollback() }()
	must(takeSpoil(ctx, storage.New(tx), token))
	if s.sweepRolledBack(token, io.EOF) {
		t.Fatal("read stale value during commit")
	}
	must(tx.Rollback())
	if !s.sweepRolledBack(token, io.EOF) {
		t.Fatal("missed rollback")
	}
	must(takeSpoil(ctx, storage.New(db), token))
	if s.sweepRolledBack(token, io.EOF) {
		t.Fatal("reopened committed token")
	}
	if err = takeSpoil(ctx, storage.New(db), token); !errors.Is(err, errRefused) {
		t.Fatal("duplicate sweep", err)
	}
}

type sweepTestConn struct {
	packetSink
	failure error
}

func (c *sweepTestConn) SetReadDeadline(time.Time) error { return nil }
func (c *sweepTestConn) Read(p []byte) (int, error)      { return copy(p, []byte{0x0f}), nil }
func (c *sweepTestConn) Write(p []byte) (int, error) {
	if c.failure != nil {
		return 0, c.failure
	}
	return c.packetSink.Write(p)
}

func TestSweepRollbackReader(t *testing.T) {
	for _, mode := range []string{"retry", "write", "cancel", "timeout", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := peerPair(t)
			s.game.npcs = cells{point{}: nil}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s.ctx = ctx
			c := &sweepTestConn{}
			s.Conn = c
			s.mp = 9
			claim := &spoilClaim{owner: s.actor.id, busy: true}
			n := &npc{revive: time.Now().Add(time.Minute)}
			n.spoil = claim
			h := &impact{spell: &attackSkill{id: 42, rank: 1, cost: 3}, sweepClaim: claim}
			var want error
			cause := pgx.ErrTxCommitRollback
			switch mode {
			case "write":
				want = io.ErrClosedPipe
			case "timeout":
				want = context.DeadlineExceeded
				cause = errors.Join(cause, want)
			case "cancel":
				want = context.Canceled
			case "unknown":
				cause = io.ErrUnexpectedEOF
				want = cause
			}
			calls, offset := 0, 0
			s.pending = []impact{{at: time.Now(), support: func(time.Time) error {
				calls++
				offset = c.buf.Len()
				if mode == "write" {
					c.failure = want
				}
				defer func() { claim.busy = false }()
				if mode == "cancel" {
					cancel()
				}
				return s.settleSweep(n, claim, "", h, cause, func() error { t.Fatal("unexpected refresh"); return nil })
			}}}
			rr := routeReader{s, time.Now().Add(time.Second)}
			var buf [1]byte
			count, err := rr.Read(buf[:])
			if calls != 1 || !errors.Is(err, want) {
				t.Fatal(calls, count, err)
			}
			if mode == "unknown" {
				if n.spoil != nil || s.mp != 6 {
					t.Fatal("unknown commit reopened")
				}
				return
			}
			if s.mp != 9 || s.sweepCandidate(n, time.Now()) != claim {
				t.Fatal("lost retry")
			}
			if mode == "retry" {
				if count != 1 || buf[0] != 0x0f || c.buf.Len() < offset+3 || c.buf.Bytes()[offset+2] != 0x25 {
					t.Fatal("missing refusal or next packet")
				}
				if _, err = rr.Read(buf[:]); err != nil || calls != 1 || s.mp != 9 {
					t.Fatal("automatic retry", err)
				}
			}
		})
	}
}
