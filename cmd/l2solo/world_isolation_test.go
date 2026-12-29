package main

import (
	"database/sql"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	worlds, err := observerWorlds(ctx, db)
	if err != nil || len(worlds) != 3 {
		t.Fatal(worlds, err)
	}
	for _, id := range []string{"12", "254"} {
		if _, status := selectObserver(httptest.NewRequest("GET", "/?server_id="+id, nil), db); status != 404 {
			t.Fatal(id, status)
		}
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
		key := storage.ListShortcutsParams{CharacterID: chars[0].ObjectID, OwnerName: "alice"}
		if saved, err := q.ListShortcuts(ctx, key); err != nil || len(saved) != 0 {
			t.Fatal(saved, err)
		}
		if n, err := q.SetShortcut(ctx, storage.SetShortcutParams{CharacterID: key.CharacterID, OwnerName: "arrival", Kind: 3}); err != nil || n != 0 {
			t.Fatal(n, err)
		}
		if id == 3 {
			if n, err := q.SetShortcut(ctx, storage.SetShortcutParams{CharacterID: key.CharacterID, OwnerName: key.OwnerName, Kind: 3}); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			defer func() {
				if err := q.DeleteShortcut(ctx, storage.DeleteShortcutParams{CharacterID: key.CharacterID, OwnerName: key.OwnerName}); err != nil {
					t.Error(err)
				}
			}()
			if err := q.InitInterludeBag(ctx, storage.InitInterludeBagParams{ObjectID: chars[0].ObjectID, OwnerName: "alice", Kit: []byte(`[{"item_id":1,"quantity":1,"equipped_slot":7}]`)}); err != nil {
				t.Fatal(err)
			}
		} else if items, err := q.ListInterludeItems(ctx, "alice"); err != nil || len(items) != 0 {
			t.Fatal(items, err)
		}
		heroes, err := queryHeroes(ctx, world, workerHeroesSQL, "samename")
		if err != nil || len(heroes) != 1 || heroes[0].Name != "SameName" || (heroes[0].Equipped == 1) != (id == 3) {
			t.Fatal(id, heroes, err)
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

func TestWorldPortRanges(t *testing.T) {
	for port := 0; port <= 65535; port++ {
		for _, edition := range []string{"interlude", "hf5", "invalid"} {
			want := (edition == "interlude" && port >= 7777 && port <= 7781) || (edition == "hf5" && port >= 7782 && port <= 7786)
			if worldPort(edition, uint16(port)) != want {
				t.Fatalf("port %d accepted incorrectly for %s", port, edition)
			}
		}
	}
}

func testWorldPorts(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO game_servers(id,name,address,port,chronicle)
 SELECT p-7700,'Slot'||p,'192.0.2.1',p,CASE WHEN p<7782 THEN 'interlude' ELSE 'hf5' END
 FROM generate_series(7777,7786) AS p ON CONFLICT(port) DO NOTHING`)
	if err != nil {
		t.Fatal(err)
	}
	var il, hf int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE chronicle='interlude'), count(*) FILTER(WHERE chronicle='hf5') FROM game_servers`).Scan(&il, &hf); err != nil || il != 5 || hf != 5 {
		t.Fatal(il, hf, err)
	}
	for _, c := range []struct {
		edition string
		port    int
		code    string
	}{
		{"interlude", 7776, "23514"}, {"interlude", 7782, "23514"}, {"hf5", 7781, "23514"}, {"hf5", 7787, "23514"},
		{"interlude", 7777, "23505"}, {"hf5", 7786, "23505"},
	} {
		if _, err = tx.ExecContext(ctx, "SAVEPOINT attempt"); err != nil {
			t.Fatal(err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO game_servers(id,name,address,port,chronicle) VALUES (201,'Extra','192.0.2.201',$1,$2)`, c.port, c.edition)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != c.code {
			t.Fatalf("%+v: %v", c, err)
		}
		if _, err = tx.ExecContext(ctx, "ROLLBACK TO attempt"); err != nil {
			t.Fatal(err)
		}
	}
}
