package main

import (
	"database/sql"
	"strings"
	"testing"

	"l2solo"
)

// Run only within TestPostgres on its empty, disposable database. Apply
// the embedded DDL in a rollback-only transaction so the archive spans
// both layouts without editing Goose history or leaving fixture worlds.
func testItemArchiveUpgrade(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	begin := func(t *testing.T) *sql.Tx {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	rollback := func(t *testing.T, tx *sql.Tx) {
		t.Helper()
		if err := tx.Rollback(); err != nil {
			t.Error(err)
		}
	}
	manager := begin(t)
	defer rollback(t, manager)
	_, err := manager.ExecContext(ctx, "SELECT pg_advisory_xact_lock(751006,2106)")
	must(err)
	migration := func(file string) (string, string) {
		t.Helper()
		data, err := l2solo.Assets.ReadFile("migrations/" + file + ".sql")
		must(err)
		up, down, ok := strings.Cut(string(data), "-- +goose Down")
		if !ok {
			t.Fatal(file)
		}
		return up, down
	}
	addTimers, dropTimers := migration("084_interlude_shadow_weapons")
	compat, revert := migration("085_restore_item_archives")
	for _, version := range []string{"083", "084", "085"} {
		t.Run(version, func(t *testing.T) {
			tx := begin(t)
			defer rollback(t, tx)
			exec := func(stmt string) {
				t.Helper()
				if _, err := tx.ExecContext(ctx, stmt); err != nil {
					t.Fatal(err)
				}
			}
			check := func(expr string) {
				t.Helper()
				var ok bool
				if err := tx.QueryRowContext(ctx, "SELECT "+expr).Scan(&ok); err != nil || !ok {
					t.Fatal(expr, err)
				}
			}
			reject := func(stmt, reason string) {
				t.Helper()
				exec("SAVEPOINT negative")
				_, err := tx.ExecContext(ctx, stmt)
				if err == nil || !strings.Contains(err.Error(), reason) {
					t.Fatal(reason, err)
				}
				exec("ROLLBACK TO negative; RELEASE negative")
			}
			if version != "085" {
				exec(revert)
			}
			if version == "083" {
				exec(dropTimers)
			}
			exec(itemArchiveFixture)
			if version == "083" {
				exec("UPDATE world_2.interlude_items SET item_id=2369,enchant_level=3 WHERE item_id=8821")
			} else {
				exec("UPDATE world_2.interlude_items SET shadow_minutes=73,shadow_tick_ms=23456 WHERE item_id=8821")
			}
			exec(`CREATE TEMP TABLE saved AS SELECT to_jsonb(i) AS row_data FROM world_2.interlude_items i;
    CREATE TEMP TABLE actors AS SELECT * FROM world_2.interlude_characters;
    SELECT public.world_wipe(2,7778,'probe',(SELECT fingerprint FROM public.world_wipe(2,7778,'probe',NULL)));
    CREATE TEMP TABLE original AS SELECT h.manifest,r.* FROM public.world_wipe_rows r JOIN public.world_wipe_history h USING(backup_id)`)
			const restore = "SELECT public.world_wipe_locked(2,7778,'probe',NULL,(SELECT backup_id FROM public.world_wipe_history WHERE world_id=2))"
			const empty = "NOT EXISTS(SELECT FROM world_2.interlude_characters) AND NOT EXISTS(SELECT FROM world_2.interlude_items) AND NOT EXISTS(SELECT FROM public.world_wipe_history WHERE restored_at IS NOT NULL)"
			check(empty)
			if version == "083" {
				exec(addTimers)
				reject(restore, "Backup verification failed for world_2.interlude_items")
				check(empty)
			}
			if version != "085" {
				exec(compat)
			}
			if version == "083" {
				exec(revert)
				exec(dropTimers)
				exec("SAVEPOINT legacy_restore")
				exec(restore)
				check("NOT EXISTS(SELECT row_data FROM saved EXCEPT SELECT to_jsonb(i) FROM world_2.interlude_items i)")
				exec("ROLLBACK TO legacy_restore")
				exec(addTimers)
				exec(compat)
			} else {
				reject(revert, "Recover timer-format item archives")
			}
			const alter = "UPDATE public.world_wipe_rows SET payload="
			const items = " WHERE source_name='world_2.interlude_items' AND payload->>'item_id'='57'; "
			reject(alter+`payload||'{"quantity":999}'`+items+restore, "Backup verification failed")
			reject(alter+`payload||'{"alien":0}'`+items+restore, "Invalid item backup layout")
			if version == "083" {
				reject(alter+`payload||'{"shadow_minutes":10,"shadow_tick_ms":0}'`+items+restore, "Invalid item backup layout")
			} else {
				reject(alter+`payload-'shadow_tick_ms'`+items+restore, "Invalid item backup layout")
				reject(alter+`payload||'{"shadow_tick_ms":1}'`+items+restore, "Backup verification failed")
			}
			reject("SELECT public.world_wipe_locked(1,7777,'probe',NULL,(SELECT backup_id FROM public.world_wipe_history WHERE world_id=2))", "query returned no rows")
			check(empty)
			exec(restore)
			check("NOT EXISTS(TABLE actors EXCEPT TABLE world_2.interlude_characters) AND (SELECT count(*) FROM world_2.interlude_characters)=1")
			check(`(SELECT count(*) FROM world_2.interlude_items)=2 AND NOT EXISTS(SELECT '{"shadow_minutes":0,"shadow_tick_ms":0}'::jsonb||row_data FROM saved EXCEPT SELECT to_jsonb(i) FROM world_2.interlude_items i)`)
			check("NOT EXISTS(TABLE original EXCEPT ALL SELECT h.manifest,r.* FROM public.world_wipe_rows r JOIN public.world_wipe_history h USING(backup_id))")
			check("(SELECT count(*) FROM public.interlude_items WHERE item_id=57 AND quantity=777)=1")
			check("EXISTS(SELECT FROM public.world_session_control WHERE server_id=2 AND paused)")
			reject(restore, "query returned no rows")
		})
	}
}

const itemArchiveFixture = `
INSERT INTO public.game_servers(id,name,address,port,command_revision,reported_at)
 VALUES(1,'KeepWorld','127.0.0.1',7777,1,now()),(2,'ResetWorld','127.0.0.1',7778,1,now());
INSERT INTO public.player_accounts(username,password_hash,disabled) VALUES('archive_probe','fixture',true);
INSERT INTO public.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face)
 VALUES('archive_probe',0,'KeepActor',0,0,0,0,0);
INSERT INTO public.interlude_bags SELECT object_id FROM public.interlude_characters;
INSERT INTO public.interlude_items(character_id,item_id,quantity) SELECT character_id,57,777 FROM public.interlude_bags;
INSERT INTO world_2.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face)
 VALUES('archive_probe',0,'ArchiveActor',0,0,0,0,0);
INSERT INTO world_2.interlude_bags SELECT object_id FROM world_2.interlude_characters;
INSERT INTO world_2.interlude_items(character_id,item_id,quantity,equipped_slot,enchant_level)
 SELECT character_id,57,123,-1,0 FROM world_2.interlude_bags UNION ALL
 SELECT character_id,8821,1,7,0 FROM world_2.interlude_bags;
`
