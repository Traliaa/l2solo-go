package main

import (
	"database/sql"
	"testing"

	"github.com/jackc/pgx/v5"
	"l2solo/internal/storage"
)

func testWorldIsolation(t *testing.T, db *sql.DB, dsn string) {
	ctx := t.Context()
	rows, err := storage.New(db).InterludeServers(ctx)
	if err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	for _, raw := range []string{"12", "0", "256", "invalid"} {
		if _, err := selectedWorld(rows, raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	row, err := selectedWorld(rows, "11")
	if err != nil || row.ID != 11 {
		t.Fatal(row, err)
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int32{3, 11} {
		world := openWorld(cfg, id)
		defer func() { _ = world.Close() }()
		q := storage.New(world)
		if chars, err := q.InterludeCharacters(ctx, "arrival"); err != nil || len(chars) != 0 {
			t.Fatal(chars, err)
		}
		a := storage.CreateInterludeCharacterParams{OwnerName: "alice", Name: "SameName", PosX: -84141, PosY: 244623, PosZ: -3729}
		if n, err := q.CreateInterludeCharacter(ctx, a); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		chars, err := q.InterludeCharacters(ctx, "alice")
		if err != nil || len(chars) != 1 {
			t.Fatal(chars, err)
		}
		if id == 3 {
			if err := q.InitInterludeBag(ctx, storage.InitInterludeBagParams{ObjectID: chars[0].ObjectID, OwnerName: "alice", Kit: []byte(`[{"item_id":1,"quantity":1,"equipped_slot":7}]`)}); err != nil {
				t.Fatal(err)
			}
		} else if items, err := q.ListInterludeItems(ctx, "alice"); err != nil || len(items) != 0 {
			t.Fatal(items, err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_12.characters(owner_name,slot,name) VALUES ('alice',0,'SameName')`); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"UPDATE game_servers SET online=true WHERE id=12",
		"UPDATE game_servers SET chronicle='hf5' WHERE id=3",
		"INSERT INTO world_11.interlude_items(character_id,item_id,quantity) SELECT character_id,1,1 FROM world_3.interlude_bags",
	} {
		if _, err := db.ExecContext(ctx, stmt); err == nil {
			t.Fatal("unexpected success", stmt)
		}
	}
	missing := openWorld(cfg, 254)
	defer func() { _ = missing.Close() }()
	if _, err := storage.New(missing).InterludeCharacters(ctx, "alice"); err == nil {
		t.Fatal("missing world fell back to live data")
	}
}
