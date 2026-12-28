package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"

	"l2solo"
)

// Called only after TestPostgres verifies its disposable schema is empty.
func testWizardSchema(t *testing.T, db *sql.DB) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	checkViolation := func(err error) {
		t.Helper()
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23514" || pg.ConstraintName != "interlude_characters_class_id_check" {
			t.Fatal("expected class check", err)
		}
	}
	version := func(want int64) {
		t.Helper()
		got, err := goose.GetDBVersionContext(ctx, db)
		must(err)
		if got != want {
			t.Fatalf("schema %d, want %d", got, want)
		}
	}
	snapshot := func() string {
		t.Helper()
		var value string
		must(db.QueryRowContext(ctx, `SELECT jsonb_agg(c ORDER BY object_id)::text FROM interlude_characters c`).Scan(&value))
		return value
	}
	must(goose.UpToContext(ctx, db, "migrations", 15))
	exec("INSERT INTO player_accounts(username,password_hash,disabled) VALUES ('wiz_a','fixture',true),('wiz_b','fixture',true)")
	exec(`INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,xp,sp)
 SELECT CASE WHEN i<=7 THEN 'wiz_a' ELSE 'wiz_b' END,(i-1)%7,'Hero'||i,id,0,0,0,0,i*1000,i
 FROM unnest(ARRAY[0,10,18,25,31,38,44,49,53]) WITH ORDINALITY AS classes(id,i)`)
	before := snapshot()
	const change = "UPDATE interlude_characters SET class_id=$1 WHERE name='Hero2'"
	reject := func(id int) { t.Helper(); _, err := db.ExecContext(ctx, change, id); checkViolation(err) }
	reject(11)
	// Only the disposable test database sees the proposed migration.
	goose.SetBaseFS(os.DirFS("testdata/wizard"))
	defer goose.SetBaseFS(l2solo.Assets)
	for range 2 {
		must(goose.UpToContext(ctx, db, "migrations", 16))
		version(16)
		if snapshot() != before {
			t.Fatal("migration changed existing characters")
		}
	}
	for _, id := range []int{-1, 1, 9, 12, 17, 26, 54, 2147483647} {
		reject(id)
	}
	exec(change, 11)
	wizard := snapshot()
	if wizard == before {
		t.Fatal("fixture not promoted")
	}
	checkViolation(goose.DownContext(ctx, db, "migrations"))
	version(16)
	if snapshot() != wizard {
		t.Fatal("failed rollback changed characters")
	}
	// Only the test fixture is restored, outside the migration.
	exec(change, 10)
	must(goose.DownContext(ctx, db, "migrations"))
	version(15)
	reject(11)
	if snapshot() != before {
		t.Fatal("rollback changed characters")
	}
	// Exercise the real 015 -> 017 upgrade on the same nine original classes.
	goose.SetBaseFS(l2solo.Assets)
	reject(4)
	reject(5)
	for range 2 {
		must(goose.UpToContext(ctx, db, "migrations", 17))
		version(17)
		if snapshot() != before {
			t.Fatal("fighter schema mutated existing characters")
		}
	}
	reject(11)
	reject(6)
	for _, class := range []int{4, 5} {
		exec(change, class)
		promoted := snapshot()
		checkViolation(goose.DownContext(ctx, db, "migrations"))
		version(17)
		if snapshot() != promoted {
			t.Fatal("failed rollback lost fighter")
		}
	}
	exec(change, 10)
	must(goose.DownContext(ctx, db, "migrations"))
	version(15)
	reject(4)
	reject(5)
	if snapshot() != before {
		t.Fatal("fighter rollback changed existing characters")
	}
	exec("DELETE FROM interlude_characters WHERE owner_name IN ('wiz_a','wiz_b')")
	exec("DELETE FROM player_accounts WHERE username IN ('wiz_a','wiz_b')")
}
