package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"l2solo/internal/gamedata"
)

// Overlay only shared fields in a read-only query. Preserve the Observer's
// original path, row number, unnamed labels and non-core properties.
const npcProjection = `WITH defs AS (
 SELECT * FROM jsonb_to_recordset($7::jsonb->'npcs')
 AS n(id int,name text,title text,type text,level int,race text,sex text)
), projected AS (
 SELECT c.path,c.seq,c.code,
 CASE WHEN n.type IN ('RaidBoss','GrandBoss') THEN 'raids' ELSE 'npcs' END AS kind,
 coalesce(NULLIF(n.name,''),split_part(split_part(c.path,'/',3),'.',1)) AS name,
 n.type AS tag,
 c.props || jsonb_build_object('id',n.id::text,'level',n.level::text,
 'type',n.type,'race',n.race,'sex',n.sex)
 || CASE WHEN c.props ? 'name' THEN jsonb_build_object('name',n.name) ELSE '{}'::jsonb END
 || CASE WHEN c.props ? 'title' THEN jsonb_build_object('title',n.title) ELSE '{}'::jsonb END AS props
 FROM world_observer.catalog c JOIN defs n ON n.id::text=c.code
 WHERE c.kind IN ('npcs','raids') AND c.path ~ '^stats/npcs/[0-9]{5}-[0-9]{5}[.]xml$'
) `

func TestNPCObserverProjection(t *testing.T) {
	root, dsn := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_OBSERVER_CATALOG")
	if root == "" || dsn == "" {
		t.Skip("requires private CT0 pack and temporary Observer catalog")
	}
	raw, err := gamedata.ConvertNPCs(root)
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("TEST_NPC_JSON"); path != "" {
		snapshot, e := os.ReadFile(path)
		if e != nil || !bytes.Equal(snapshot, raw) {
			t.Fatal("local NPC snapshot differs from XML", e)
		}
		raw = snapshot
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var count, ids, changed int
	check := strings.Replace(npcProjection, "$7", "$1", 1) + `
 SELECT count(*),count(DISTINCT p.code),count(*) FILTER(WHERE
 (p.kind,p.name,p.tag,p.props) IS DISTINCT FROM (c.kind,c.name,c.tag,c.props))
 FROM projected p JOIN world_observer.catalog c USING(path,seq)`
	if err = tx.QueryRowContext(t.Context(), check, string(raw)).Scan(&count, &ids, &changed); err != nil {
		t.Fatal(err)
	}
	if count != gamedata.NPCCount || ids != count || changed != 0 {
		t.Fatal(count, ids, changed)
	}
	// Keep custom templates in the search universe, including overlapping IDs.
	overlay := npcProjection + `, combined AS (
 SELECT * FROM projected
 UNION ALL
 SELECT path,seq,code,kind,name,tag,props FROM world_observer.catalog
 WHERE kind IN ('npcs','raids') AND path LIKE 'stats/npcs/custom/%'
 ), ` + strings.ReplaceAll(strings.TrimPrefix(catalogSQL, "WITH "), "world_observer.catalog", "combined")
	for _, test := range []struct{ kind, q string }{{"npcs", "35060"}, {"npcs", "13015"}, {"npcs", "Monster"}, {"raids", "29001"}} {
		args := []any{test.kind, test.q, 0, "", "", ""}
		var old, next []byte
		if err = tx.QueryRowContext(t.Context(), catalogSQL, args...).Scan(&old); err != nil {
			t.Fatal(err)
		}
		if err = tx.QueryRowContext(t.Context(), overlay, append(args, string(raw))...).Scan(&next); err != nil {
			t.Fatal(err)
		}
		var result struct{ Total int }
		if json.Unmarshal(old, &result) != nil || result.Total == 0 || !bytes.Equal(old, next) {
			t.Errorf("catalog response differs or empty for %s", test.q)
		}
	}
	t.Logf("%d projected rows, %d changed", count, changed)
}
