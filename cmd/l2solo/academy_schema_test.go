package main

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
)

// Called by TestPostgres only after verifying the database starts empty.
func testAcademyUpgrade(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(stmt string) { t.Helper(); _, err := db.ExecContext(ctx, stmt); must(err) }
	check := func(stmt string, args ...any) {
		t.Helper()
		var ok bool
		must(db.QueryRowContext(ctx, stmt, args...).Scan(&ok))
		if !ok {
			t.Fatal(stmt, args)
		}
	}
	up := func(version int64) { t.Helper(); must(goose.UpToContext(ctx, db, "migrations", version)) }
	up(40)
	exec("INSERT INTO game_servers(id,name,address,port) VALUES(201,'BeforeClans','127.0.0.1',7778)")
	up(50)
	exec("INSERT INTO game_servers(id,name,address,port) VALUES(202,'BeforeAlliance','127.0.0.1',7779)")
	check("SELECT to_regclass('world_201.interlude_clans') IS NULL AND to_regclass('world_202.interlude_clans') IS NOT NULL")
	up(80)
	exec(`INSERT INTO game_servers(id,name,address,port,chronicle) VALUES
 (203,'AfterAcademy','127.0.0.1',7780,'interlude'),(204,'OtherEdition','127.0.0.1',7782,'hf5')`)
	check("SELECT to_regclass('world_204.interlude_academy') IS NULL")
	verify := func() {
		t.Helper()
		check("SELECT EXISTS(SELECT FROM pg_trigger WHERE tgrelid='public.game_servers'::regclass AND tgname='world_academy')")
		for _, ns := range []string{"public", "world_201", "world_202", "world_203"} {
			check(`SELECT count(*)=2 FROM information_schema.columns WHERE table_schema=$1 AND table_name='interlude_characters'
 AND column_name IN ('qa_dion_leg','qa_dion_until_ms') AND is_nullable='NO'`, ns)
			check(`SELECT count(*)=3 FROM information_schema.columns WHERE table_schema=$1 AND table_name='interlude_characters'
 AND column_name IN ('current_hp','current_mp','current_cp') AND is_nullable='YES'`, ns)
			check(`SELECT count(*)=8 AND bool_and(target.relnamespace=src.relnamespace)
 FROM pg_constraint k JOIN pg_class src ON src.oid=k.conrelid JOIN pg_class target ON target.oid=k.confrelid
 WHERE src.relnamespace=$1::text::regnamespace AND k.contype='f'
 AND src.relname IN ('interlude_academy','interlude_academies','interlude_clans','interlude_members','interlude_classes','interlude_profession_vars')`, ns)
			check(`SELECT EXISTS(SELECT FROM pg_attribute WHERE attrelid=($1::text||'.interlude_clans')::regclass
 AND attname='alliance' AND attnotnull AND NOT attisdropped)`, ns)
			check(`SELECT NOT EXISTS(SELECT FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') AND NOT rolsuper
 AND NOT (has_schema_privilege(oid,$1::text,'USAGE')
 AND has_table_privilege(oid,$1::text||'.interlude_academies','SELECT')
 AND has_table_privilege(oid,$1::text||'.interlude_academy','SELECT')
 AND has_table_privilege(oid,$1::text||'.interlude_academies','INSERT')
 AND has_column_privilege(oid,$1::text||'.interlude_academy','apprentice','INSERT')
 AND has_column_privilege(oid,$1::text||'.interlude_academy','sponsor','UPDATE')
 AND NOT has_column_privilege(oid,$1::text||'.interlude_academy','sponsor','INSERT')
 AND NOT has_column_privilege(oid,$1::text||'.interlude_academy','apprentice','UPDATE')
 AND NOT has_table_privilege(oid,$1::text||'.interlude_academy','DELETE')))`, ns)
		}
	}
	verify()
	exec(`INSERT INTO player_accounts(username,password_hash,disabled) VALUES('academy_probe','fixture',true);
 INSERT INTO world_201.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,xp,sp)
 VALUES('academy_probe',0,'ProbeClan',0,0,0,0,0,0,0);
 INSERT INTO world_201.interlude_clans(leader,name,rank) SELECT object_id,'AcademyClan',5 FROM world_201.interlude_characters;
 INSERT INTO world_201.interlude_academies(clan,name) SELECT leader,'AcademyUnit' FROM world_201.interlude_clans`)
	reject := func(reason string) {
		t.Helper()
		if err := goose.DownContext(ctx, db, "migrations"); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("expected %q, got %v", reason, err)
		}
		verify()
	}
	reject("Archive academy membership before downgrade")
	check("SELECT EXISTS(SELECT FROM world_201.interlude_academies WHERE name='AcademyUnit')")
	exec(`DELETE FROM world_201.interlude_academies;
 INSERT INTO world_201.interlude_quests(character_id,quest_id,stage) SELECT leader,501,2 FROM world_201.interlude_clans`)
	reject("Active clan quests in world_201")
	exec("DELETE FROM world_201.interlude_quests WHERE quest_id=501")
	must(goose.DownContext(ctx, db, "migrations"))
	check("SELECT to_regclass('world_201.interlude_academies') IS NULL AND EXISTS(SELECT FROM world_201.interlude_clans WHERE name='AcademyClan')")
	up(80)
	verify()
	// Only the four namespaces created in this otherwise empty test database.
	exec(`DELETE FROM game_servers WHERE id IN (201,202,203,204);
 DELETE FROM bot_profile WHERE server_id IN (201,202,203);
 DROP SCHEMA world_201,world_202,world_203,world_204 CASCADE;
 DELETE FROM player_accounts WHERE username='academy_probe'`)
}
