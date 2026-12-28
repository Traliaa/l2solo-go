package interlude

import (
	"database/sql"
	"errors"
	"math"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	q402 "l2solo/internal/interlude/quest402"
	"l2solo/internal/storage"
)

func TestKnightJournalPostgres(t *testing.T) {
	dsn, root := os.Getenv("TEST_CT0_REWARD_DB"), os.Getenv("TEST_CT0_0127")
	if dsn == "" || root == "" {
		t.Skip("requires disposable PostgreSQL and operator pack")
	}
	t.Setenv("TEST_QUEST404_DB", dsn)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pack, err := loadGamePack(root, "")
	must(err)
	if len(pack.fighters) == 0 {
		t.Fatal("requires Knight data")
	}
	ctx, open, a, c := quest404Database(t)
	b := open()
	j := q402.Journal{Owner: c.owner, Character: c.id, Level19XP: pack.experience.ToLevel[19]}
	exec := func(query string, n any) { t.Helper(); _, err := a.ExecContext(ctx, query, c.id, n); must(err) }
	load := func(db *sql.DB) q402.Snapshot { t.Helper(); s, e := j.Load(ctx, db); must(e); return s }
	login := func() q402.Snapshot {
		t.Helper()
		db := open()
		q := storage.New(db)
		rows, e := q.InterludeCharacters(ctx, c.owner)
		must(e)
		s := &play{ctx: ctx, user: c.owner, game: &Game{db: db, q: q, gamePack: pack}, chars: rows, selected: &rows[0]}
		must(s.loadBags(ctx))
		saved := load(db)
		for _, id := range []int32{1161, 1162, 1163, 1164, 1168, 1169, 1170, 1171, 1172, 1173, 1271} {
			if int(s.count(id)) != saved.Count(id) {
				t.Fatal("bag mismatch", id)
			}
		}
		if s.count(57) != 123 || s.selected.Xp != saved.XP || s.selected.Sp != saved.SP {
			t.Fatal("unrelated inventory or progress changed")
		}
		return saved
	}
	choice := func(npc int32, page int) q402.Event { return q402.Event{Kind: q402.Choice, NPC: npc, Page: page} }
	start := choice(30417, 8)
	finish := choice(30417, 14)
	var state q402.State
	apply := func(event q402.Event, want bool) {
		t.Helper()
		ok, e := j.Apply(ctx, a, state, event)
		must(e)
		if ok != want {
			t.Fatalf("event %+v changed=%t", event, ok)
		}
		state = load(b).State
	}
	exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", j.Level19XP)
	apply(start, false)
	exec("UPDATE interlude_characters SET class_id=0,xp=$2 WHERE object_id=$1", j.Level19XP-1)
	apply(start, false)
	exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", j.Level19XP)
	other := j
	other.Owner = "unrelated"
	if ok, e := other.Apply(ctx, b, state, start); ok || !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("owner", ok, e)
	}
	apply(start, true)
	for _, job := range []struct {
		npc, mob    int32
		page, quota int
	}{{30332, 20775, 2, 10}, {30289, 27024, 3, 12}, {30379, 20038, 2, 20}} {
		apply(finish, false)
		apply(choice(job.npc, job.page), true)
		for i := range job.quota {
			previous := state
			kill := q402.Event{Kind: q402.Defeat, NPC: job.mob}
			apply(kill, true)
			if i == 4 {
				if login().State != state {
					t.Fatal("lost partial stack")
				}
				if ok, e := j.Apply(ctx, b, previous, kill); ok || e != nil {
					t.Fatal("stale kill", ok, e)
				}
			}
		}
		apply(q402.Event{Kind: q402.Conversation, NPC: job.npc}, true)
	}
	ready := login()
	if ready.Count(1162)+ready.Count(1163)+ready.Count(1164) != 3 {
		t.Fatal("missing coins")
	}
	exec("UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", math.MaxInt32)
	ok, err := j.Apply(ctx, a, ready.State, finish)
	var pg *pgconn.PgError
	if ok || !errors.As(err, &pg) || pg.Code != "22003" {
		t.Fatal("expected payout overflow", ok, err)
	}
	exec("UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", ready.SP)
	if login() != ready {
		t.Fatal("partial payout")
	}
	raceFinish(t, ctx, open(), a, b, c, func(db *sql.DB) (bool, error) { return j.Apply(ctx, db, ready.State, finish) })
	done := login()
	if done.Count(1161) != 1 || done.Count(1271) != 0 || done.XP != ready.XP+3200 || done.SP != ready.SP+1500 {
		t.Fatal("wrong reward", done)
	}
	for _, expected := range []q402.State{ready.State, done.State} {
		if ok, e := j.Apply(ctx, b, expected, finish); ok || e != nil || login() != done {
			t.Fatal("repeat payout", ok, e)
		}
	}
}
