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
	// Preserve both Fighter promotions during the Wizard upgrade.
	exec("UPDATE interlude_characters SET class_id=4 WHERE name='Hero1'")
	fighters := snapshot()
	for range 2 {
		must(goose.UpToContext(ctx, db, "migrations", 18))
		version(18)
		if snapshot() != fighters {
			t.Fatal("Wizard migration mutated fighters")
		}
	}
	reject(6)
	reject(12)
	exec(change, 11)
	promoted := snapshot()
	reject(15)
	for range 2 {
		must(goose.UpToContext(ctx, db, "migrations", 20))
		version(20)
		if snapshot() != promoted {
			t.Fatal("Cleric upgrade changed Wizard")
		}
	}
	reject(16)
	exec(change, 15)
	cleric := snapshot()
	reject(1)
	reject(7)
	for range 2 {
		must(goose.UpToContext(ctx, db, "migrations", 21))
		version(21)
		if snapshot() != cleric {
			t.Fatal("fighter paths mutated Cleric")
		}
	}
	reject(19)
	reject(22)
	must(goose.UpToContext(ctx, db, "migrations", 22))
	version(22)
	reject(26)
	reject(29)
	must(goose.UpToContext(ctx, db, "migrations", 23))
	version(23)
	reject(32)
	reject(35)
	must(goose.UpToContext(ctx, db, "migrations", 24))
	version(24)
	reject(39)
	reject(42)
	must(goose.UpToContext(ctx, db, "migrations", 25))
	version(25)
	reject(45)
	reject(47)
	must(goose.UpToContext(ctx, db, "migrations", 26))
	version(26)
	reject(50)
	reject(54)
	must(goose.UpToContext(ctx, db, "migrations", 27))
	version(27)
	reject(56)
	must(goose.UpToContext(ctx, db, "migrations", 28))
	version(28)
	reject(57)
	exec(change, 56)
	artisan := snapshot()
	checkViolation(goose.DownContext(ctx, db, "migrations"))
	version(28)
	if snapshot() != artisan {
		t.Fatal("failed rollback lost Artisan")
	}
	exec(change, 44)
	must(goose.DownContext(ctx, db, "migrations"))
	version(27)
	reject(56)
	reject(51)
	reject(55)
	for _, class := range []int{50, 54} {
		exec(change, class)
		before := snapshot()
		checkViolation(goose.DownContext(ctx, db, "migrations"))
		version(27)
		if snapshot() != before {
			t.Fatal("failed rollback lost character", class)
		}
	}
	exec(change, 44)
	for _, quest := range []int{416, 417} {
		exec("INSERT INTO interlude_quests(character_id,quest_id,stage,path_counter) SELECT object_id,$1,14,1 FROM interlude_characters WHERE name='Hero2'", quest)
		var pg *pgconn.PgError
		if err := goose.DownContext(ctx, db, "migrations"); !errors.As(err, &pg) || pg.Code != "23514" {
			t.Fatal("expected blocked quest rollback", err)
		}
		version(27)
		var counter int
		must(db.QueryRowContext(ctx, "SELECT path_counter FROM interlude_quests WHERE quest_id=$1", quest).Scan(&counter))
		if counter != 1 {
			t.Fatal("lost path counter")
		}
		exec("DELETE FROM interlude_quests WHERE quest_id=$1", quest)
	}
	must(goose.DownContext(ctx, db, "migrations"))
	version(26)
	reject(50)
	reject(54)
	reject(46)
	reject(48)
	for _, class := range []int{45, 47} {
		exec(change, class)
		orc := snapshot()
		checkViolation(goose.DownContext(ctx, db, "migrations"))
		version(26)
		if snapshot() != orc {
			t.Fatal("failed rollback lost orc", class)
		}
	}
	exec(change, 44)
	must(goose.DownContext(ctx, db, "migrations"))
	version(25)
	reject(45)
	reject(47)
	reject(40)
	reject(43)
	for _, class := range []int{39, 42} {
		exec(change, class)
		elf := snapshot()
		checkViolation(goose.DownContext(ctx, db, "migrations"))
		version(25)
		if snapshot() != elf {
			t.Fatal("failed rollback lost dark mystic", class)
		}
	}
	exec(change, 15)
	must(goose.DownContext(ctx, db, "migrations"))
	version(24)
	reject(39)
	reject(42)
	reject(33)
	reject(36)
	for _, class := range []int{32, 35} {
		exec(change, class)
		elf := snapshot()
		checkViolation(goose.DownContext(ctx, db, "migrations"))
		version(24)
		if snapshot() != elf {
			t.Fatal("failed rollback lost dark fighter", class)
		}
	}
	exec(change, 15)
	must(goose.DownContext(ctx, db, "migrations"))
	version(23)
	reject(32)
	reject(35)
	reject(27)
	reject(30)
	for _, class := range []int{26, 29} {
		exec(change, class)
		elf := snapshot()
		checkViolation(goose.DownContext(ctx, db, "migrations"))
		version(23)
		if snapshot() != elf {
			t.Fatal("failed rollback lost elf", class)
		}
	}
	exec(change, 15)
	must(goose.DownContext(ctx, db, "migrations"))
	version(22)
	reject(26)
	reject(29)
	reject(20)
	reject(23)
	for _, class := range []int{19, 22} {
		exec(change, class)
		elf := snapshot()
		checkViolation(goose.DownContext(ctx, db, "migrations"))
		version(22)
		if snapshot() != elf {
			t.Fatal("failed rollback lost elf", class)
		}
	}
	exec(change, 15)
	must(goose.DownContext(ctx, db, "migrations"))
	version(21)
	reject(19)
	reject(22)
	reject(2)
	reject(8)
	for _, class := range []int{1, 7} {
		exec(change, class)
		fighter := snapshot()
		checkViolation(goose.DownContext(ctx, db, "migrations"))
		version(21)
		if snapshot() != fighter {
			t.Fatal("failed rollback lost fighter", class)
		}
	}
	exec(change, 15)
	must(goose.DownContext(ctx, db, "migrations"))
	version(20)
	reject(1)
	reject(7)
	checkViolation(goose.DownContext(ctx, db, "migrations"))
	version(20)
	if snapshot() != cleric {
		t.Fatal("failed rollback lost Cleric")
	}
	exec(change, 11)
	must(goose.DownContext(ctx, db, "migrations"))
	version(19)
	must(goose.DownContext(ctx, db, "migrations"))
	version(18)
	reject(15)
	checkViolation(goose.DownContext(ctx, db, "migrations"))
	version(18)
	if snapshot() != promoted {
		t.Fatal("failed rollback lost Wizard")
	}
	exec(change, 5)
	must(goose.DownContext(ctx, db, "migrations"))
	version(17)
	reject(11)
	if snapshot() != fighters {
		t.Fatal("Wizard migration rollback mutated fighters")
	}
	goose.SetBaseFS(l2solo.Assets)
	exec("UPDATE interlude_characters SET class_id=0 WHERE name='Hero1'")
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
