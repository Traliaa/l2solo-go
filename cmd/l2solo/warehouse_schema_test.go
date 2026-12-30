package main

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

// testWorldIsolation created the same character name in two CT0 worlds.
func testWarehouseIsolation(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	exec := func(stmt string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	check := func() {
		t.Helper()
		var ok bool
		if err := db.QueryRowContext(ctx, `SELECT to_regclass('world_12.interlude_warehouse_items') IS NULL AND
 (SELECT count(*)=3 FROM (VALUES ('public'),('world_3'),('world_11')) w(ns)
 WHERE (SELECT count(*)=2 FROM pg_constraint k WHERE k.conrelid=(ns||'.interlude_warehouse_items')::regclass
 AND k.contype='f' AND k.confrelid IN ((ns||'.interlude_characters')::regclass,(ns||'.interlude_clans')::regclass))
 AND EXISTS(SELECT FROM pg_attrdef a JOIN pg_depend d ON d.classid='pg_attrdef'::regclass AND d.objid=a.oid
 WHERE a.adrelid=(ns||'.interlude_warehouse_items')::regclass AND d.refclassid='pg_class'::regclass
 AND d.refobjid=pg_get_serial_sequence(ns||'.interlude_items','object_id')::regclass)
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname IN ('soloapp','l2solo_web')
 AND has_table_privilege(oid,ns||'.interlude_warehouse_items','SELECT,INSERT,UPDATE,DELETE'))
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') AND NOT (
 has_schema_privilege(oid,ns,'USAGE') AND has_sequence_privilege(oid,pg_get_serial_sequence(ns||'.interlude_items','object_id'),'USAGE')
 AND has_table_privilege(oid,ns||'.interlude_warehouse_items','SELECT')
 AND has_table_privilege(oid,ns||'.interlude_warehouse_items','INSERT')
 AND has_column_privilege(oid,ns||'.interlude_warehouse_items','quantity','UPDATE')
 AND has_column_privilege(oid,ns||'.interlude_items','quantity','UPDATE')
 AND has_column_privilege(oid,ns||'.interlude_bags','warehouse_lock','UPDATE')
 AND has_column_privilege(oid,ns||'.interlude_members','warehouse_lock','UPDATE')
 AND has_table_privilege(oid,ns||'.interlude_warehouse_items','DELETE'))))`).Scan(&ok); err != nil || !ok {
			t.Fatal("warehouse ownership, identity or grants", err)
		}
	}
	check()
	// Reapply to existing worlds as well as checking newly provisioned ones.
	if err := goose.DownTo(db, "migrations", 68); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(db, "migrations", 69); err != nil {
		t.Fatal(err)
	}
	check()
	exec(`INSERT INTO world_3.interlude_clans(leader,name) SELECT object_id,'Stock' FROM world_3.interlude_characters WHERE name='SameName'`)
	exec(`INSERT INTO world_3.interlude_warehouse_items(clan_id,item_id,quantity,enchant_level) SELECT leader,1,1,16 FROM world_3.interlude_clans WHERE name='Stock'`)
	exec(`INSERT INTO world_3.interlude_warehouse_items(character_id,item_id,quantity) SELECT leader,57,3 FROM world_3.interlude_clans WHERE name='Stock'`)
	testWarehouseRollback(t, db)
	for _, tc := range []struct{ stmt, code string }{
		{`DELETE FROM world_3.interlude_clans WHERE name='Stock'`, "23503"},
		{`INSERT INTO world_11.interlude_warehouse_items(clan_id,item_id,quantity) SELECT leader,1,1 FROM world_3.interlude_clans WHERE name='Stock'`, "23503"},
		{`INSERT INTO world_3.interlude_warehouse_items(item_id,quantity) VALUES(1,1)`, "23514"},
		{`UPDATE world_3.interlude_warehouse_items SET character_id=clan_id WHERE clan_id IS NOT NULL`, "23514"},
		{`UPDATE world_3.interlude_warehouse_items SET quantity=2 WHERE enchant_level=16`, "23514"},
	} {
		_, err := db.ExecContext(ctx, tc.stmt)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != tc.code {
			t.Fatal(tc.stmt, err)
		}
	}
	if err := goose.Down(db, "migrations"); err == nil || !strings.Contains(err.Error(), "Empty warehouse before downgrade") {
		t.Fatal("unsafe warehouse downgrade", err)
	}
	check()
	var intact bool
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*)=2 AND sum(quantity)=4 AND max(enchant_level)=16 FROM world_3.interlude_warehouse_items)
 AND NOT EXISTS(SELECT FROM world_11.interlude_warehouse_items) AND NOT EXISTS(SELECT FROM public.interlude_warehouse_items)`).Scan(&intact); err != nil || !intact {
		t.Fatal("warehouse contents after failed downgrade", err)
	}
	exec("DELETE FROM world_3.interlude_warehouse_items")
	exec("DELETE FROM world_3.interlude_clans WHERE name='Stock'")
}

// Exercise the shared ID space and the identity override used for intact gear.
func testWarehouseRollback(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	const withdraw = `WITH taken AS (
 DELETE FROM world_3.interlude_warehouse_items WHERE clan_id IS NOT NULL RETURNING *
 ) INSERT INTO world_3.interlude_items(object_id,character_id,item_id,quantity,enchant_level)
 OVERRIDING SYSTEM VALUE SELECT object_id,clan_id,item_id,quantity,enchant_level FROM taken RETURNING object_id`
	var id int32
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.QueryRowContext(ctx, withdraw).Scan(&id); err != nil {
		t.Fatal(err)
	}
	_, err = tx.ExecContext(ctx, "UPDATE world_3.interlude_items SET quantity=0 WHERE object_id=$1", id)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23514" {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM world_3.interlude_warehouse_items WHERE object_id=$1 AND enchant_level=16)
 AND NOT EXISTS(SELECT FROM world_3.interlude_items WHERE object_id=$1)`, id).Scan(&ok); err != nil || !ok {
		t.Fatal("failed transfer", err)
	}
	var moved int32
	if err := db.QueryRowContext(ctx, withdraw).Scan(&moved); err != nil || moved != id {
		t.Fatal("withdraw", moved, err)
	}
	if err := db.QueryRowContext(ctx, withdraw).Scan(&moved); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("duplicate withdrawal", err)
	}
	if err := db.QueryRowContext(ctx, `WITH taken AS (
 DELETE FROM world_3.interlude_items WHERE object_id=$1 RETURNING *
 ) INSERT INTO world_3.interlude_warehouse_items(object_id,clan_id,item_id,quantity,enchant_level)
 SELECT object_id,character_id,item_id,quantity,enchant_level FROM taken RETURNING object_id`, id).Scan(&moved); err != nil || moved != id {
		t.Fatal("deposit", moved, err)
	}
}
