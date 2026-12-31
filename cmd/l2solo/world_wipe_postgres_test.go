package main

import (
	"database/sql"
	"testing"
)

// Called only by TestPostgres on its disposable cluster after goose.Up.
// Keep the supervisor lease on a different connection. Neither tx commits.
func testWorldWipeIsolation(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	begin := func() *sql.Tx {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	rollback := func(tx *sql.Tx) {
		t.Helper()
		if err := tx.Rollback(); err != nil {
			t.Error(err)
		}
	}
	manager := begin()
	defer rollback(manager)
	if _, err := manager.ExecContext(ctx, "SELECT pg_advisory_xact_lock(751006,2106)"); err != nil {
		t.Fatal(err)
	}
	tx := begin()
	defer rollback(tx)
	if _, err := tx.ExecContext(ctx, wipeIsolationSQL); err != nil {
		t.Fatal(err)
	}
}

const wipeIsolationSQL = `
INSERT INTO public.game_servers(id,name,address,port,command_revision,reported_at)
 VALUES(1,'KeepWorld','127.0.0.1',7777,1,now()),(2,'ResetWorld','127.0.0.1',7778,1,now());
INSERT INTO public.player_accounts(username,password_hash,disabled) VALUES('wipe_probe','fixture',true);
INSERT INTO world_2.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face)
 VALUES('wipe_probe',0,'WipeLeader',0,0,0,0,0),('wipe_probe',1,'WipeStudent',0,0,0,0,0);
DO $$
DECLARE
 chief integer; pupil integer; fp text; archive bigint;
BEGIN
 SELECT object_id INTO STRICT chief FROM world_2.interlude_characters WHERE slot=0;
 SELECT object_id INTO STRICT pupil FROM world_2.interlude_characters WHERE slot=1;
 INSERT INTO world_2.interlude_clans(leader,name,rank,alliance,imperium,reputation)
  VALUES(chief,'WipeClan',5,chief,true,23);
 INSERT INTO world_2.interlude_alliances VALUES(chief,'WipeAlliance');
 INSERT INTO world_2.interlude_ally_crests(leader,image) VALUES(chief,decode('deaf','hex'));
 INSERT INTO world_2.interlude_ally_penalties VALUES(chief,1,now());
 INSERT INTO world_2.interlude_members(member,clan) VALUES(chief,chief),(pupil,chief);
 INSERT INTO world_2.interlude_academies VALUES(chief,'WipeAcademy');
 INSERT INTO world_2.interlude_academy VALUES(pupil,chief);
 INSERT INTO world_2.interlude_macros VALUES(pupil,1001,'[{"id":1000}]');
 INSERT INTO public.four_sepulchers(server_id,manager,expires_ms,visit)
  SELECT id,31921,4102444800000,jsonb_build_object('Members',jsonb_build_array(pupil)) FROM public.game_servers WHERE id IN (1,2);
 SELECT fingerprint INTO STRICT fp FROM public.world_wipe(2,7778,'probe',NULL);
 BEGIN
  UPDATE public.four_sepulchers SET revision=1 WHERE server_id=2;
  PERFORM public.world_wipe(2,7778,'probe',fp);
  RAISE EXCEPTION 'Stale preview accepted';
 EXCEPTION WHEN raise_exception THEN
  IF SQLERRM<>'World preview expired' THEN RAISE; END IF;
 END;
 -- Activity in another world cannot invalidate the preview.
 UPDATE public.four_sepulchers SET revision=7 WHERE server_id=1;
 PERFORM public.world_wipe(2,7778,'probe',fp);
 SELECT backup_id INTO STRICT archive FROM public.world_wipe_history WHERE world_id=2;
 IF EXISTS(SELECT FROM world_2.interlude_characters)
  OR EXISTS(SELECT FROM public.four_sepulchers WHERE server_id=2)
  OR NOT EXISTS(SELECT FROM public.four_sepulchers WHERE server_id=1 AND revision=7)
  OR NOT EXISTS(SELECT FROM public.player_accounts WHERE username='wipe_probe' AND disabled)
  OR (SELECT count(*) FROM public.world_wipe_rows WHERE backup_id=archive AND source_name='public.four_sepulchers')<>1
  OR EXISTS(SELECT FROM public.world_wipe_rows WHERE backup_id=archive AND source_name='public.four_sepulchers'
            AND payload->>'server_id' IS DISTINCT FROM '2') THEN
  RAISE EXCEPTION 'Invalid wipe scope';
 END IF;
 UPDATE public.four_sepulchers SET revision=8 WHERE server_id=1;
 PERFORM public.world_wipe_locked(2,7778,'probe',NULL,archive);
 IF NOT EXISTS(SELECT FROM public.four_sepulchers WHERE server_id=1 AND revision=8)
  OR NOT EXISTS(SELECT FROM public.four_sepulchers WHERE server_id=2 AND revision=0 AND visit->'Members'=jsonb_build_array(pupil))
  OR NOT EXISTS(SELECT FROM world_2.interlude_academy WHERE apprentice=pupil AND sponsor=chief)
  OR NOT EXISTS(SELECT FROM world_2.interlude_academies WHERE clan=chief AND name='WipeAcademy')
  OR NOT EXISTS(SELECT FROM world_2.interlude_macros WHERE character_id=pupil AND entries='[{"id":1000}]')
  OR NOT EXISTS(SELECT FROM world_2.interlude_ally_crests WHERE leader=chief AND image=decode('deaf','hex'))
  OR NOT EXISTS(SELECT FROM world_2.interlude_ally_penalties WHERE clan=chief)
  OR NOT EXISTS(SELECT FROM world_2.interlude_clans WHERE leader=chief AND imperium AND reputation=23) THEN
  RAISE EXCEPTION 'Incomplete or cross-world recovery';
 END IF;
END $$;
`
