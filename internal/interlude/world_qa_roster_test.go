package interlude

import (
	"database/sql"
	"os"
	"slices"
	"testing"
)

// Exercise the deployed allocator before any hand-built characters or game ticks.
func testWorldOneRoster(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, script := range []string{"world_one_trio.sql", "world_one_population.sql"} {
		data, err := os.ReadFile("../../scripts/" + script)
		must(err)
		_, err = db.ExecContext(ctx, string(data))
		must(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	defer func() { _ = tx.Rollback() }()
	exec := func(q string, args ...any) {
		t.Helper()
		_, e := tx.ExecContext(ctx, q, args...)
		must(e)
	}
	exec(`UPDATE bot_profile SET settings=settings || '{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"54"}'::jsonb WHERE server_id=1`)
	type starter struct {
		actor, class   int
		username, name string
	}
	snapshot := func(end int) []starter {
		t.Helper()
		var accounts, characters int
		must(tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM player_accounts),(SELECT count(*) FROM interlude_characters)`).Scan(&accounts, &characters))
		if accounts != end || characters != end {
			t.Fatalf("end=%d accounts=%d characters=%d", end, accounts, characters)
		}
		rows, e := tx.QueryContext(ctx, `SELECT r.slot,r.actor,c.class_id,r.username,r.name
   FROM world_one_population_ready r JOIN interlude_characters c ON c.object_id=r.actor
   WHERE c.xp=0 AND c.class_id=r.starter AND r.first_class=r.starter ORDER BY r.slot`)
		must(e)
		defer func() { _ = rows.Close() }()
		var got []starter
		for rows.Next() {
			var slot int
			var a starter
			must(rows.Scan(&slot, &a.actor, &a.class, &a.username, &a.name))
			if slot != len(got)+1 {
				t.Fatalf("non-contiguous ready roster at slot %d, want %d", slot, len(got)+1)
			}
			got = append(got, a)
		}
		must(rows.Err())
		if len(got) != end {
			t.Fatalf("ready=%d want %d zero-XP starters", len(got), end)
		}
		return got
	}
	allocate := func(first, last int) {
		t.Helper()
		exec("SET LOCAL ROLE l2solo_game")
		exec("SELECT public.ensure_world_one_starters($1,$2)", first, last)
		exec("RESET ROLE")
	}
	before := snapshot(3)
	counts := map[int]int{}
	base := []int{0, 10, 18, 25, 31, 38, 44, 49, 53}
	for _, end := range []int{18, 36, 54} {
		first := len(before) + 1
		allocate(first, end)
		after := snapshot(end)
		if !slices.Equal(before, after[:first-1]) {
			t.Fatalf("wave %d-%d changed previous slots", first, end)
		}
		wave := map[int]int{}
		for _, a := range after[first-1:] {
			if !slices.Contains(base, a.class) {
				t.Fatalf("non-starter class %d", a.class)
			}
			counts[a.class]++
			wave[a.class]++
		}
		t.Logf("slots %d-%d classes %v", first, end, wave)
		allocate(first, end)
		if !slices.Equal(after, snapshot(end)) {
			t.Fatalf("repeat changed slots %d-%d", first, end)
		}
		before = after
	}
	allocate(12, 29)
	if !slices.Equal(before, snapshot(54)) {
		t.Fatal("overlapping request changed roster")
	}
	var missing []int
	for _, id := range base {
		if counts[id] == 0 {
			missing = append(missing, id)
		}
	}
	t.Logf("generated slots 4-54 classes %v, missing %v", counts, missing)
	// Retain existing coverage while allowing the missing CT0 starters to appear.
	for _, id := range []int{0, 10, 18, 31, 44, 53} {
		if counts[id] == 0 {
			t.Errorf("lost class %d in generated roster", id)
		}
	}
}
