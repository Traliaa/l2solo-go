package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// In addition to qaCartDB's isolation checks, require an opt-in cluster
// with migration 061. SQLc qualifies public.visible_loot explicitly.
// Its world_name must refer to this connection's temporary schema.
func qaDropDB(t *testing.T) *sql.DB {
	t.Helper()
	db := qaCartDB(t)
	ctx := t.Context()
	var enabled bool
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(current_setting('l2solo.qa_drops',true),'')='on'").Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Skip("requires disposable loot cluster with 061")
	}
	if _, err := db.ExecContext(ctx, "CREATE TEMP TABLE qa_drop_scope(id integer)"); err != nil {
		t.Fatal(err)
	}
	var isolated bool
	if err := db.QueryRowContext(ctx, "SELECT current_schema()::regnamespace::oid=pg_my_temp_schema() AND pg_my_temp_schema()<>0").Scan(&isolated); err != nil || !isolated {
		t.Fatal("missing temporary schema")
	}
	return db
}

func TestCT0GroupPayment(t *testing.T) {
	db := qaDropDB(t)
	ctx := t.Context()
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL)")
	exec("CREATE TEMP TABLE interlude_items(object_id serial PRIMARY KEY,character_id integer NOT NULL,item_id integer NOT NULL,quantity integer NOT NULL CHECK(quantity>0),equipped_slot integer NOT NULL DEFAULT -1,enchant_level integer NOT NULL DEFAULT 0,shadow_minutes integer NOT NULL DEFAULT 0,shadow_tick_ms integer NOT NULL DEFAULT 60000,CONSTRAINT reject_recipe CHECK(item_id<>1805))")
	exec("INSERT INTO interlude_characters VALUES (1,'one'),(2,'two')")
	a, b := &participant{id: 1, owner: "one"}, &participant{id: 2, owner: "two"}
	r := &partyRoster{members: []*participant{b, a}, mode: 3, cursor: &lootCursor{}}
	for _, actor := range r.members {
		actor.party.Store(r)
		actor.here.Store(&presence{level: 41})
	}
	g := &Game{}
	g.db, g.q = db, storage.New(db)
	g.defs = itemDefs{1805: {stackable: true}, 1785: {stackable: true}}
	s := &play{ctx: ctx, game: g}
	s.actor = a
	d := npcData{Level: 41, Groups: []dropGroup{excuroMaterials(), {100, []dropEntry{{1785, 3, 3, 100}}}}}
	var drops []*pile
	for _, v := range d.roll(41, func() float64 { return 0 }) {
		drops = append(drops, &pile{item: v.ID, count: v.Min, owner: a.id, at: time.Now(), duration: 5 * time.Minute, token: newDropToken(), saved: true, stack: 1})
	}
	if len(drops) != 2 || drops[0].item != 1805 || drops[1].item != 1785 {
		t.Fatal("invalid group roll")
	}
	save := func(batch []*pile) error {
		return s.exchange(func(ctx context.Context, q *storage.Queries) error { return saveKillDrops(ctx, q, batch) })
	}
	if err := save(drops); err != nil {
		t.Fatal(err)
	}
	if err := save([]*pile{drops[1], drops[0]}); err == nil {
		t.Fatal("duplicate snapshot accepted")
	}
	check := func(left, first, second, cursor int) {
		t.Helper()
		rows, err := g.q.LoadVisibleLoot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, row := range rows {
			var saved visibleDrop
			if err := json.Unmarshal(row, &saved); err != nil {
				t.Fatal(err)
			}
			for i, v := range drops {
				if v.token == saved.Token {
					if i < len(drops)-left || v.item != saved.Item || v.count != saved.Count {
						t.Fatal("wrong ground record", i, saved.Item, saved.Count)
					}
					found++
				}
			}
		}
		if found != left {
			t.Fatal("ground", found, left)
		}
		var x, y, total int
		if err = db.QueryRowContext(ctx, "SELECT COALESCE(sum(quantity) FILTER(WHERE character_id=1 AND item_id=1805),0),COALESCE(sum(quantity) FILTER(WHERE character_id=2 AND item_id=1785),0),COALESCE(sum(quantity),0) FROM pg_temp.interlude_items").Scan(&x, &y, &total); err != nil {
			t.Fatal(err)
		}
		if x != first || y != second || total != first+second || r.cursor.index != cursor {
			t.Fatal("distribution", x, y, total, r.cursor.index)
		}
	}
	claim := func(v *pile) error { return s.shareDrop(r, map[int32]int32{v.item: v.count}, point{}, false, v) }
	check(2, 0, 0, 0)
	if err := claim(drops[0]); err == nil {
		t.Fatal("expected inventory rollback")
	}
	check(2, 0, 0, 0)
	exec("ALTER TABLE pg_temp.interlude_items DROP CONSTRAINT reject_recipe")
	if err := s.shareDrop(r, map[int32]int32{1805: 2}, point{}, false, drops[0]); err == nil {
		t.Fatal("inflated reward accepted")
	}
	if err := s.shareDrop(r, map[int32]int32{1805: 1, 1785: 1}, point{}, false, drops[0]); err == nil {
		t.Fatal("extra reward accepted")
	}
	check(2, 0, 0, 0)
	if err := claim(drops[0]); err != nil {
		t.Fatal(err)
	}
	check(1, 1, 0, 1)
	if err := claim(drops[0]); err == nil {
		t.Fatal("duplicate claim")
	}
	check(1, 1, 0, 1)
	if err := claim(drops[1]); err != nil {
		t.Fatal(err)
	}
	check(0, 1, 3, 0)
	if err := claim(drops[1]); err == nil {
		t.Fatal("duplicate second claim")
	}
	check(0, 1, 3, 0)

	// Another kill, same group results. Reversing pickup order changes
	// the turn recipients, never the number of items minted.
	for _, v := range drops {
		v.token = newDropToken()
	}
	if err := save(drops); err != nil {
		t.Fatal(err)
	}
	changed := *drops[0]
	changed.count++
	if err := claim(&changed); err == nil {
		t.Fatal("stale quantity consumed original token")
	}
	check(2, 1, 3, 0)
	for _, v := range []*pile{drops[1], drops[0]} {
		if err := claim(v); err != nil {
			t.Fatal(err)
		}
		if err := claim(v); err == nil {
			t.Fatal("reverse replay")
		}
	}
	var count, correct int
	if err := db.QueryRowContext(ctx, "SELECT count(*), count(*) FILTER(WHERE item_id=1805 AND quantity=1 OR item_id=1785 AND quantity=3) FROM pg_temp.interlude_items").Scan(&count, &correct); err != nil || count != 4 || correct != 4 || r.cursor.index != 0 {
		t.Fatal("reversed delivery", err, count, correct, r.cursor.index)
	}
}
