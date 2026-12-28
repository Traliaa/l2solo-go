package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"

	q404 "l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

// TEST_QUEST404_DB must point to a disposable PostgreSQL 17 database with
// the game's existing tables through 015. Only test characters are inserted.
func quest404Database(t *testing.T) (context.Context, func() *sql.DB, *sql.DB, characterKey) {
	t.Helper()
	dsn := os.Getenv("TEST_QUEST404_DB")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func() *sql.DB {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		must(err)
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { must(db.Close()) })
		return db
	}
	a := open()
	c := characterKey{owner: fmt.Sprintf("q404_%d", time.Now().UnixNano())}
	_, err := a.ExecContext(ctx, `INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)`, c.owner)
	must(err)
	t.Cleanup(func() {
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, err := a.ExecContext(ctx, "DELETE FROM interlude_characters WHERE owner_name=$1", c.owner)
		must(err)
		_, err = a.ExecContext(ctx, "DELETE FROM player_accounts WHERE username=$1", c.owner)
		must(err)
	})
	must(a.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,xp,sp)
 VALUES ($1,0,$2,10,0,0,0,0,0,17) RETURNING object_id`, c.owner, fmt.Sprintf("Q%x", time.Now().UnixNano()&0xfffffffffff)).Scan(&c.id))
	_, err = a.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", c.id)
	must(err)
	_, err = a.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,123)", c.id)
	must(err)
	return ctx, open, a, c
}

func TestPostgresQuest404(t *testing.T) {
	ctx, open, a, c := quest404Database(t)
	b := open()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := a.ExecContext(ctx, query, args...)
		must(err)
	}
	// Reload from an independent connection, with no in-memory quest state.
	reload := func() savedQuest {
		t.Helper()
		tx, err := b.BeginTx(ctx, nil)
		must(err)
		defer func() { _ = tx.Rollback() }()
		saved, err := c.read(ctx, tx)
		must(err)
		return saved
	}
	start := q404.Event{Kind: q404.Confirm, NPC: 30391, Class: 10, Level: 99}
	ok, err := c.apply(ctx, a, q404.State{}, start)
	must(err)
	if ok {
		t.Fatal("trusted event level")
	}
	exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, level19XP)
	other := characterKey{owner: "another", id: c.id}
	if ok, err := other.apply(ctx, a, q404.State{}, start); ok || !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("owner check", ok, err)
	}
	route := newRoute404(t, ctx, c)
	session := route.session
	session.game.db = a
	session.game.q = storage.New(a)
	for i, e := range []q404.Event{
		start, {Kind: q404.Talk, NPC: 30411}, {Kind: q404.Kill, NPC: 20359}, {Kind: q404.Talk, NPC: 30411},
		{Kind: q404.Talk, NPC: 30412}, {Kind: q404.Confirm, NPC: 30410}, {Kind: q404.Talk, NPC: 30412},
		{Kind: q404.Talk, NPC: 30413}, {Kind: q404.Kill, NPC: 27030}, {Kind: q404.Kill, NPC: 27030},
		{Kind: q404.Talk, NPC: 30413}, {Kind: q404.Talk, NPC: 30409}, {Kind: q404.Kill, NPC: 20021}, {Kind: q404.Talk, NPC: 30409},
	} {
		before := reload()
		route.handle = func(got q404.Event) (bool, error) {
			if got.Kind != e.Kind || got.NPC != e.NPC {
				t.Fatalf("step %d: %+v", i, got)
			}
			return c.apply(ctx, a, before.State, got)
		}
		var dispatch func() (bool, error)
		if e.Kind == q404.Kill {
			mob := &npc{id: int32(i + 100), hp: 3, maxHP: 3, data: &npcData{Type: "Monster", ID: e.NPC}}
			session.visible[mob.id] = mob
			if changed, err := route.hit(session, mob, 1); err != nil || changed || mob.hp != 2 {
				t.Fatal("nonlethal hit", err)
			}
			dispatch = func() (bool, error) { return route.hit(session, mob, 2) }
		} else {
			cmd := "Script"
			if e.Kind == q404.Confirm {
				cmd = accept404
				if e.NPC == 30410 {
					cmd = feather404
				}
			}
			must(route.show(testNPC404(session, e.NPC, cmd)))
			dispatch = func() (bool, error) { return route.packet(session, packet{0x21}.text(cmd)) }
		}
		ok, err := dispatch()
		must(err)
		if changed, err := dispatch(); err != nil || changed {
			t.Fatal("duplicate dispatch", i, err)
		}
		if !ok {
			t.Fatalf("refused %+v at %d", e, before.Stage)
		}
		if ok, err := c.apply(ctx, a, before.State, e); err != nil || ok {
			t.Fatal("stale event", e, err)
		}
		if before.Stage == 8 && before.Items[1287-q404.FirstItem] == 0 {
			b = open() // reconnect between the two kills, with the same journal stage
		}
		after := reload()
		if after.Stage == 8 && e.Kind == q404.Kill && after.Items[1287-q404.FirstItem] != 1 {
			t.Fatal("first pebble")
		}
	}
	ready := reload()
	if ready.State != (q404.State{Stage: 13, Items: [13]int32{2: 1, 5: 1, 8: 1, 11: 1}}) || ready.xp != level19XP || ready.sp != 17 {
		t.Fatal(ready)
	}
	var finish q404.Event
	route.handle = func(got q404.Event) (bool, error) { finish = got; return false, nil }
	must(route.show(testNPC404(session, 30391, "Script")))
	_, err = route.packet(session, packet{0x21}.text("Script"))
	must(err)
	if finish != (q404.Event{Kind: q404.Talk, NPC: 30391}) {
		t.Fatal("missing Parina turn-in", finish)
	}
	// Overflow the last UPDATE, after the journal and item writes.
	exec("UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", c.id, math.MaxInt32)
	before := reload()
	ok, err = c.apply(ctx, a, before.State, finish)
	var pgErr *pgconn.PgError
	if ok || !errors.As(err, &pgErr) || pgErr.Code != "22003" || reload() != before {
		t.Fatal("payout rollback", ok, err)
	}
	exec("UPDATE interlude_characters SET sp=17 WHERE object_id=$1", c.id)
	raceFinish(t, ctx, open(), a, b, c, func(db *sql.DB) (bool, error) { return c.apply(ctx, db, ready.State, finish) })
	b = open()
	final := reload()
	if final.State != (q404.State{Items: [13]int32{12: 1}}) || final.xp != level19XP+3200 || final.sp != 2037 || final.class != 10 {
		t.Fatal("payout", final)
	}
	for _, s := range []q404.State{ready.State, final.State} {
		if ok, err := c.apply(ctx, a, s, finish); err != nil || ok || reload() != final {
			t.Fatal("repeated payout", ok, err)
		}
	}
	var adena int32
	must(a.QueryRowContext(ctx, "SELECT quantity FROM interlude_items WHERE character_id=$1 AND item_id=57", c.id).Scan(&adena))
	if adena != 123 {
		t.Fatal("unrelated inventory changed")
	}
}

// Hold the character until both independent sessions have reached FOR UPDATE.
func raceFinish(t *testing.T, ctx context.Context, gate, a, b *sql.DB, c characterKey, apply func(*sql.DB) (bool, error)) {
	t.Helper()
	var first, second int
	for db, pid := range map[*sql.DB]*int{a: &first, b: &second} {
		if err := db.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(pid); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := gate.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, "SELECT object_id FROM interlude_characters WHERE object_id=$1 FOR UPDATE", c.id); err != nil {
		t.Fatal(err)
	}
	type result struct {
		ok  bool
		err error
	}
	results := make(chan result, 2)
	for _, db := range []*sql.DB{a, b} {
		go func() {
			ok, err := apply(db)
			results <- result{ok, err}
		}()
	}
	for {
		var blocked bool
		err = tx.QueryRowContext(ctx, `SELECT cardinality(pg_blocking_pids($1))>0 AND cardinality(pg_blocking_pids($2))>0`, first, second).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	r1, r2 := <-results, <-results
	if r1.err != nil || r2.err != nil || r1.ok == r2.ok {
		t.Fatal("concurrent turn-in", r1, r2)
	}
}
