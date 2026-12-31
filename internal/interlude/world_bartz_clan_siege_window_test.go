package interlude

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"l2solo/internal/storage"
)

type siegeWindowFixture struct {
	castle                storage.InterludeCastle
	sides                 []storage.SiegeClansRow
	readCastle, readSides error
	lookedUp              bool
}

func (f *siegeWindowFixture) CastleStatus(_ context.Context, id int32) (storage.InterludeCastle, error) {
	if id != 1 {
		return storage.InterludeCastle{}, errors.New("unexpected castle")
	}
	return f.castle, f.readCastle
}

func (f *siegeWindowFixture) SiegeClans(_ context.Context, p storage.SiegeClansParams) ([]storage.SiegeClansRow, error) {
	f.lookedUp = true
	if p.Castle != 1 || p.StartAt != f.castle.StartAt {
		return nil, errors.New("different siege")
	}
	return f.sides, f.readSides
}

func TestBartzClanSiegeWindow(t *testing.T) {
	start := time.Unix(100000, 0)
	for _, tc := range []struct {
		offset time.Duration
		held   bool
	}{
		{-10*time.Minute - time.Nanosecond, false}, {-10 * time.Minute, true}, {-time.Second, true}, {0, true}, {2*time.Hour - time.Nanosecond, true}, {2 * time.Hour, false},
	} {
		f := &siegeWindowFixture{castle: storage.InterludeCastle{StartAt: start}, sides: []storage.SiegeClansRow{{Clan: 44}}}
		err := checkClanSiegeWindow(t.Context(), f, 44, start.Add(tc.offset))
		if f.lookedUp != tc.held || errors.Is(err, errRefused) != tc.held || !tc.held && err != nil {
			t.Fatal(tc, err)
		}
	}
}

func TestBartzClanSiegeSides(t *testing.T) {
	now := time.Unix(100000, 0)
	for _, tc := range []struct {
		name   string
		want   error
		lookup bool
	}{
		{"missing", nil, false}, {"owner", errRefused, false}, {"invalid owner", nil, true}, {"other", nil, true}, {"defence", errRefused, true}, {"castle failure", context.Canceled, false}, {"roster failure", context.DeadlineExceeded, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &siegeWindowFixture{castle: storage.InterludeCastle{StartAt: now}, sides: []storage.SiegeClansRow{{Clan: 88}}}
			switch tc.name {
			case "missing":
				f.readCastle = sql.ErrNoRows
			case "owner", "invalid owner":
				f.castle.Lord = sql.NullInt32{Int32: 44, Valid: tc.name == "owner"}
			case "other":
				f.castle.Lord = sql.NullInt32{Int32: 88, Valid: true}
			case "defence":
				f.sides = append(f.sides, storage.SiegeClansRow{Clan: 44, Defending: true})
			case "castle failure":
				f.readCastle = context.Canceled
			case "roster failure":
				f.readSides = context.DeadlineExceeded
			}
			if err := checkClanSiegeWindow(t.Context(), f, 44, now); !errors.Is(err, tc.want) || f.lookedUp != tc.lookup {
				t.Fatal(err, f.lookedUp)
			}
		})
	}
}

func TestBartzClanSiegeScope(t *testing.T) {
	w, _, _ := clanPlanFixture(t)
	t.Setenv(clanSiegeWindowFlag, "")
	if w.bartzClanWorkEnabled(clanSiegeWindowFlag) {
		t.Fatal("disabled")
	}
	t.Setenv(clanSiegeWindowFlag, "1")
	if !w.bartzClanWorkEnabled(clanSiegeWindowFlag) {
		t.Fatal("world one")
	}
	w.g.server.ID = 2
	if w.bartzClanWorkEnabled(clanSiegeWindowFlag) {
		t.Fatal("other world")
	}
	w.g.server.ID = 1
	w.qa = true
	if w.bartzClanWorkEnabled(clanSiegeWindowFlag) {
		t.Fatal("QA")
	}
}

// TestWorldOneTrio on the disposable treasury database only. The caller
// verifies launch on this same monster after the test registration is gone.
func testClanSiegeWindowStorage(t *testing.T, w *worldTrio, mob *npc, now time.Time) time.Time {
	t.Helper()
	t.Setenv(clanSiegeWindowFlag, "1")
	ctx := t.Context()
	p := w.parties[0]
	leader := p.members[0].actor.id
	now = now.Truncate(time.Microsecond)
	start := now.Add(10 * time.Minute)
	exec := logisticsSQL(t, w)
	exec("INSERT INTO interlude_castles(castle,start_at) VALUES(1,$1)", start)
	exec("INSERT INTO interlude_attackers(castle,clan,start_at,defending,waiting) VALUES(1,$1,$2,true,true)", leader, start)
	if err := checkClanSiegeWindow(ctx, w.g.q, leader, now); err != nil {
		t.Fatal("pending application", err)
	}
	exec("UPDATE interlude_attackers SET waiting=false WHERE castle=1 AND clan=$1 AND start_at=$2", leader, start)
	if got, err := w.tryBartzClanExpedition(now); err != nil || got != nil || w.clanPlans.run != nil || p.focus != nil || w.claims[mob] != nil || !w.clanPlans.expedition.next.Equal(now.Add(5*time.Second)) {
		t.Fatal("approved defender launched hunt or lost retry", err)
	}
	sides, err := w.g.q.SiegeClans(ctx, storage.SiegeClansParams{Castle: 1, StartAt: start})
	if err != nil || len(sides) != 1 || !sides[0].Defending || sides[0].Clan != leader {
		t.Fatal("registration changed", err)
	}
	exec("DELETE FROM interlude_attackers WHERE castle=1 AND clan=$1 AND start_at=$2", leader, start)
	castle, err := w.g.q.CastleStatus(ctx, 1)
	if err != nil || !castle.StartAt.Equal(start) {
		t.Fatal("siege clock changed", err)
	}
	t.Log("verified Gludio waiting list, approved defence at ten minutes and released expedition target")
	return now.Add(6 * time.Second)
}
