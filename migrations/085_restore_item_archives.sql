-- +goose Up
SET LOCAL lock_timeout='3s';
-- Preserve the OID, caller grants and security settings of the 082 function.
-- Do not update either the archived JSON or its original manifest.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.world_wipe_locked(p_id integer,p_port integer,p_actor text,p_expected text,p_restore bigint)
RETURNS TABLE(characters bigint,fingerprint text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp
 SET TimeZone='UTC' SET DateStyle='ISO, YMD' SET bytea_output='hex' SET row_security=off AS $$
DECLARE
 legacy_items boolean:=false;
 item_json text;
 ns text := CASE WHEN p_id=1 THEN 'public' ELSE 'world_'||p_id END;
 srv public.game_servers%ROWTYPE;
 hist public.world_wipe_history%ROWTYPE;
 names text[]:=ARRAY['characters','bags','items','quests','profession_vars','classes',
  'tutorial','training','recipes','fishing_championship','fishing_potion','skill_state',
  'raid_timers','dragons','adventure','sin_eaters','clans','members','castles','attackers',
  'cabal','profession_pets','profession_pet_items','profession_pet_skills','shortcuts','warehouse_items',
  'alliances','ally_penalties','ally_crests','macros','academies','academy'];
 sources text[]:='{}';
 rels oid[]:='{}';
 -- Use one scope for preview, archive, deletion and both restore checks.
 shared_names text[]:=ARRAY['public.solo_pickups','public.visible_loot','public.spoil_corpses','public.four_sepulchers'];
 filters jsonb:='{}';
 extra text[]:='{}';
 registries text[]:=ARRAY['public.world_one_trio','public.world_one_starters','public.world_two_starters','public.world_one_qa'];
 src text; tab text; pred text; q text;
 visit_fk oid; rid oid; owner_id oid; n bigint; changed bigint; profile_revision bigint; prior_pause boolean; control_state jsonb;
 digest text; part jsonb; summary jsonb:='{}'; bad boolean;
 i integer; archive bigint; manager_pid integer;
BEGIN
 IF p_id IS NULL OR p_id NOT BETWEEN 1 AND 255 OR p_port IS NULL OR p_port NOT BETWEEN 7777 AND 7781
    OR p_actor IS NULL OR btrim(p_actor)='' OR octet_length(p_actor)>256
    OR pg_is_in_recovery() OR current_setting('transaction_isolation')<>'read committed'
    OR current_setting('session_replication_role')<>'origin'
    OR (p_restore IS NOT NULL AND p_expected IS NOT NULL) THEN
  RAISE EXCEPTION 'Invalid maintenance request';
 END IF;
 -- Lock the same row used by RequestWorld and BootstrapWorld. Require an
 -- explicit stop and a fresh report by an elected supervisor.
 SELECT * INTO STRICT srv FROM public.game_servers WHERE id=p_id AND port=p_port
  -- ListServers uses the legacy online flag only before the first
  -- heartbeat. A missing, future or stale report cannot authorize a wipe.
  AND chronicle='interlude' AND NOT wanted AND runtime_state='offline'
  AND command_revision>0 AND reported_at>clock_timestamp()-interval '15 seconds'
  AND reported_at<=clock_timestamp()
  FOR UPDATE NOWAIT;
 SELECT pid INTO STRICT manager_pid FROM pg_locks WHERE locktype='advisory' AND granted
  AND database=(SELECT oid FROM pg_database WHERE datname=current_database())
  AND classid=751006 AND objid=2106 AND objsubid=2 AND mode='ExclusiveLock' AND pid<>pg_backend_pid();
 IF NOT pg_try_advisory_xact_lock(127836,7776+p_id)
  OR (p_id=1 AND NOT pg_try_advisory_xact_lock(127837,1))
  OR NOT pg_try_advisory_xact_lock(751072,hashtext(ns)) THEN
  RAISE EXCEPTION 'Cannot confirm exclusive world ownership';
 END IF;
 -- FK to game_servers blocks a new assignment, including an in-flight
 -- login. Lock expired rows too, to prevent concurrent renewal.
 PERFORM 1 FROM public.player_sessions WHERE server_id=p_id FOR UPDATE NOWAIT;
 IF EXISTS(SELECT FROM public.player_sessions WHERE server_id=p_id AND expires_at>clock_timestamp()) THEN
  RAISE EXCEPTION 'World sessions remain';
 END IF;
 SELECT revision INTO STRICT profile_revision FROM public.bot_profile WHERE server_id=p_id
  FOR UPDATE NOWAIT;
 -- 083 is installed after this function. Do not silently run without it.
 IF NOT EXISTS(SELECT FROM pg_class WHERE oid=to_regclass('public.world_session_control')
    AND relowner=(SELECT relowner FROM pg_class WHERE oid='public.game_servers'::regclass)
    AND relkind='r' AND NOT relhasrules AND NOT relrowsecurity) THEN
  RAISE EXCEPTION 'Session control unavailable';
 END IF;
 -- Match enqueueWorldAction. Expiry alone is not proof of shutdown:
 -- the worker fence, manager lease, bot locks and exclusive world write
 -- locks are required on both calls. A late completion changes the digest.
 EXECUTE 'SELECT c.paused,to_jsonb(c),
   (c.status=''queued'' AND c.requested_at>clock_timestamp()-interval ''15 seconds'') OR
   (c.status=''saving'' AND c.requested_at>clock_timestamp()-interval ''2 minutes'')
   FROM public.world_session_control c WHERE c.server_id=$1 FOR UPDATE NOWAIT'
  INTO prior_pause,control_state,bad USING p_id;
 IF bad THEN RAISE EXCEPTION 'World control pending'; END IF;
 IF to_regclass('public.local_bot_runtime') IS NOT NULL THEN
  EXECUTE 'SELECT EXISTS(SELECT FROM public.local_bot_runtime WHERE world=$1 AND (active<>0 OR state<>''off''))'
   INTO bad USING p_id;
  IF bad THEN RAISE EXCEPTION 'Bots not stopped'; END IF;
 END IF;
 IF to_regclass('public.local_loot_journal') IS NOT NULL THEN
  IF NOT pg_try_advisory_xact_lock(127836,6101) THEN RAISE EXCEPTION 'Loot replay active'; END IF;
  EXECUTE 'SELECT EXISTS(SELECT FROM public.local_loot_journal WHERE delivered_at IS NULL)' INTO bad;
  IF bad THEN RAISE EXCEPTION 'Unscoped loot replay pending'; END IF;
 END IF;
 IF p_restore IS NOT NULL THEN
  SELECT * INTO STRICT hist FROM public.world_wipe_history WHERE backup_id=p_restore AND world_id=p_id
   AND revision+1=srv.command_revision AND restored_at IS NULL FOR UPDATE NOWAIT;
 END IF;

 -- Explicit parent-first order. Unknown tables, unexpected cascades,
 -- partitions, rewrite rules and untrusted owners must never be adopted.
 SELECT relowner INTO STRICT owner_id FROM pg_class WHERE oid='public.interlude_characters'::regclass;
 FOREACH tab IN ARRAY names LOOP
  sources:=array_append(sources,format('%I.interlude_%s',ns,tab));
 END LOOP;
 IF p_id=1 THEN
  sources:=sources||ARRAY['public.bot_market_prices','public.bot_olympiad',
   'public.bot_errands','public.bot_clan_issues','public.bot_aid_memory'];
  extra:=ARRAY['local_bot_relations','world_one_trio','world_one_starters','world_one_qa'];
 ELSIF p_id=2 THEN
  extra:=ARRAY['world_two_starters'];
 END IF;
 FOREACH tab IN ARRAY extra LOOP
  IF to_regclass('public.'||tab) IS NOT NULL THEN sources:=array_append(sources,'public.'||tab); END IF;
 END LOOP;
 sources:=sources||shared_names;
 FOREACH src IN ARRAY sources LOOP
  rid:=src::regclass;
  IF NOT EXISTS(SELECT FROM pg_class WHERE oid=rid AND relkind='r' AND relowner=owner_id
    AND NOT relispartition AND NOT relhasrules AND NOT relrowsecurity AND relpersistence='p') THEN
   RAISE EXCEPTION 'Unsupported world relation %',src;
  END IF;
  IF src=ANY(shared_names) THEN
   filters:=filters||jsonb_build_object(src,CASE WHEN src='public.four_sepulchers'
    THEN format('server_id=%s',p_id) ELSE format('world_name=%L',ns) END);
   EXECUTE format('LOCK TABLE ONLY %s IN ROW EXCLUSIVE MODE NOWAIT',src);
   IF NOT EXISTS(SELECT FROM pg_trigger WHERE tgrelid=rid AND tgname='wipe_guard'
    AND tgfoid='public.world_wipe_guard()'::regprocedure AND tgenabled='O') THEN
    RAISE EXCEPTION 'Missing world guard';
   END IF;
  ELSE
   filters:=filters||jsonb_build_object(src,'true');
   EXECUTE format('LOCK TABLE ONLY %s IN SHARE ROW EXCLUSIVE MODE NOWAIT',src);
  END IF;
  IF src::regclass::oid<>rid THEN RAISE EXCEPTION 'World relation changed'; END IF;
  rels:=array_append(rels,rid);
 END LOOP;
 -- Only the validated visit-to-server key may cross into the directory.
 SELECT oid INTO STRICT visit_fk FROM pg_constraint
 WHERE contype='f' AND convalidated AND conrelid='public.four_sepulchers'::regclass
  AND confrelid='public.game_servers'::regclass
  AND conkey=ARRAY[(SELECT attnum FROM pg_attribute WHERE attrelid='public.four_sepulchers'::regclass AND attname='server_id')]
  AND confkey=ARRAY[(SELECT attnum FROM pg_attribute WHERE attrelid='public.game_servers'::regclass AND attname='id')];
 IF EXISTS(SELECT FROM pg_class WHERE relnamespace=ns::regnamespace
   AND relkind IN ('r','p','f') AND starts_with(relname,'interlude_')
   AND relname<>'interlude_gm_events' AND NOT oid=ANY(rels))
  OR EXISTS(SELECT FROM pg_inherits WHERE inhparent=ANY(rels) OR inhrelid=ANY(rels))
  OR EXISTS(SELECT FROM pg_trigger WHERE tgrelid=ANY(rels) AND NOT tgisinternal
    AND tgfoid<>'public.world_wipe_guard()'::regprocedure)
  OR EXISTS(SELECT FROM pg_constraint WHERE contype='f' AND (
    (confrelid=ANY(rels) AND (NOT conrelid=ANY(rels) OR conrelid=ANY(ARRAY[
     'public.solo_pickups'::regclass::oid,'public.spoil_corpses'::regclass::oid,
     'public.visible_loot'::regclass::oid,'public.four_sepulchers'::regclass::oid])))
    OR (conrelid=ANY(rels) AND (NOT convalidated OR
      (NOT confrelid=ANY(rels) AND confrelid<>'public.player_accounts'::regclass AND oid<>visit_fk))))) THEN
  RAISE EXCEPTION 'Unrecognized world dependency';
 END IF;

 -- Compute the multiset digest in PostgreSQL. Only the count and aggregate
 -- hash leave the database. Per-row hashes preserve duplicate rows.
 characters:=0;
 FOREACH src IN ARRAY sources LOOP
  pred:=filters->>src;
  q:=format('SELECT count(*),encode(sha256(coalesce(string_agg(h,''''::bytea ORDER BY h),''''::bytea)),''hex'')
    FROM (SELECT sha256(convert_to(to_jsonb(t)::text,''UTF8'')) h FROM ONLY %s t WHERE %s) z',src,pred);
  EXECUTE q INTO n,digest;
  IF src=sources[1] THEN characters:=n; END IF;
  IF src=ANY(registries) THEN
   PERFORM public.world_wipe_registry(src,ns,p_restore IS NOT NULL);
   IF p_restore IS NOT NULL AND n IS DISTINCT FROM (hist.manifest->src->>'count')::bigint THEN
    RAISE EXCEPTION 'Registry size changed';
   END IF;
  ELSIF src=ns||'.interlude_fishing_championship' THEN
   IF n<>1 THEN RAISE EXCEPTION 'Missing championship singleton'; END IF;
   IF p_restore IS NOT NULL THEN
    EXECUTE format('SELECT standings<>''{}''::jsonb FROM %s',src) INTO bad;
    IF bad THEN RAISE EXCEPTION 'New championship results'; END IF;
   END IF;
  ELSIF p_restore IS NOT NULL AND n<>0 THEN
   RAISE EXCEPTION 'Cannot replace new world data';
  END IF;
  part:=jsonb_build_object('count',n,'digest',digest,'oid',src::regclass::oid::bigint);
  summary:=summary||jsonb_build_object(src,part);
 END LOOP;
 fingerprint:=encode(sha256(convert_to(jsonb_build_array(current_database(),p_id,srv.name,p_port,
  srv.address,srv.command_revision,profile_revision,prior_pause,control_state,p_actor,summary)::text,'UTF8')),'hex');
 IF p_expected IS NULL AND p_restore IS NULL THEN
  RETURN NEXT;
  RETURN;
 END IF;
 IF p_restore IS NULL THEN
  IF p_expected IS DISTINCT FROM fingerprint THEN RAISE EXCEPTION 'World preview expired'; END IF;
  IF EXISTS(SELECT FROM public.world_wipe_history WHERE world_id=p_id AND revision=srv.command_revision-1
     AND restored_at IS NULL) THEN RAISE EXCEPTION 'Previous wipe still recoverable'; END IF;
  INSERT INTO public.world_wipe_history(world_id,revision,operator_name,characters,fingerprint,manifest,previous_pause)
   VALUES(p_id,srv.command_revision,p_actor,characters,fingerprint,summary,prior_pause)
   RETURNING backup_id INTO archive;
 ELSE
  archive:=hist.backup_id;
  IF (SELECT count(*) FROM jsonb_object_keys(hist.manifest))<>cardinality(sources) THEN
   RAISE EXCEPTION 'Backup layout changed';
  END IF;
 END IF;

 -- Verify exact round-trip through each actual composite type, both when
 -- making the backup and again before recovery. Never trust a row count alone.
 FOREACH src IN ARRAY sources LOOP
  pred:=filters->>src;
  IF p_restore IS NULL THEN
   EXECUTE format('INSERT INTO public.world_wipe_rows(backup_id,source_name,payload)
    SELECT $1,$2,to_jsonb(t) FROM ONLY %s t WHERE %s',src,pred) USING archive,src;
   part:=summary->src;
  ELSE
   part:=hist.manifest->src;
  END IF;
  item_json:='to_jsonb(t)';
  IF src=ns||'.interlude_items' THEN
   -- A table snapshot has a single layout. Require an exact typed round
   -- trip, including the key set. Missing both keys is only a candidate
   -- for 083 until its original count, OID and digest also match.
   SELECT EXISTS(SELECT FROM public.world_wipe_rows b
    WHERE b.backup_id=archive AND b.source_name=src
      AND NOT (b.payload ?| ARRAY['shadow_minutes','shadow_tick_ms'])) INTO legacy_items;
   IF legacy_items THEN
    IF p_restore IS NULL THEN RAISE EXCEPTION 'Missing item timers'; END IF;
    item_json:='(to_jsonb(t)-''shadow_minutes''-''shadow_tick_ms'')';
   END IF;
   EXECUTE format('SELECT EXISTS(SELECT FROM public.world_wipe_rows b
    CROSS JOIN LATERAL jsonb_populate_record(NULL::%s,b.payload) t
    WHERE b.backup_id=$1 AND b.source_name=$2 AND b.payload IS DISTINCT FROM %s)',src,item_json)
    INTO bad USING archive,src;
   IF bad THEN RAISE EXCEPTION 'Invalid item backup layout'; END IF;
  END IF;
  EXECUTE format('SELECT count(*),encode(sha256(coalesce(string_agg(h,''''::bytea ORDER BY h),''''::bytea)),''hex'')
   FROM (SELECT sha256(convert_to(%s::text,''UTF8'')) h FROM public.world_wipe_rows b
    CROSS JOIN LATERAL jsonb_populate_record(NULL::%s,b.payload) t
    WHERE b.backup_id=$1 AND b.source_name=$2 AND %s) z',item_json,src,pred)
   INTO n,digest USING archive,src;
  IF part IS DISTINCT FROM jsonb_build_object('count',n,'digest',digest,'oid',src::regclass::oid::bigint)
    OR n<>(SELECT count(*) FROM public.world_wipe_rows WHERE backup_id=archive AND source_name=src) THEN
   RAISE EXCEPTION 'Backup verification failed for %',src;
  END IF;
 END LOOP;

 IF p_restore IS NULL THEN
  FOR i IN REVERSE cardinality(sources)..1 LOOP
   src:=sources[i];
   pred:=filters->>src;
   IF src='public.world_one_qa' THEN
    CONTINUE; -- ON DELETE SET NULL, followed by verification below.
   ELSIF src=ANY(registries) THEN
    EXECUTE format('UPDATE ONLY %s SET actor=NULL',src);
   ELSE
    EXECUTE format('DELETE FROM ONLY %s WHERE %s',src,pred);
   END IF;
   GET DIAGNOSTICS changed=ROW_COUNT;
   IF changed<>(summary->src->>'count')::bigint THEN RAISE EXCEPTION 'Unexpected cascade'; END IF;
  END LOOP;
  EXECUTE format('INSERT INTO %I.interlude_fishing_championship(singleton,standings) VALUES(true,''{}'')',ns);
 ELSE
  EXECUTE format('DELETE FROM ONLY %I.interlude_fishing_championship',ns);
  FOREACH src IN ARRAY sources LOOP
   IF src=ANY(registries) THEN
    EXECUTE format('UPDATE ONLY %s r SET actor=(b.payload->>''actor'')::integer
     FROM public.world_wipe_rows b WHERE b.backup_id=$1 AND b.source_name=$2
     AND (to_jsonb(r)-''actor'')=(b.payload-''actor'')',src) USING archive,src;
   ELSIF legacy_items AND src=ns||'.interlude_items' THEN
    EXECUTE format('INSERT INTO %s OVERRIDING SYSTEM VALUE SELECT t.* FROM public.world_wipe_rows b
     CROSS JOIN LATERAL jsonb_populate_record(NULL::%s,b.payload || $3) t
     WHERE b.backup_id=$1 AND b.source_name=$2',src,src)
     USING archive,src,jsonb_build_object('shadow_minutes',0,'shadow_tick_ms',0);
   ELSE
    EXECUTE format('INSERT INTO %s OVERRIDING SYSTEM VALUE SELECT t.* FROM public.world_wipe_rows b
    CROSS JOIN LATERAL jsonb_populate_record(NULL::%s,b.payload) t WHERE b.backup_id=$1 AND b.source_name=$2',src,src)
    USING archive,src;
   END IF;
   GET DIAGNOSTICS changed=ROW_COUNT;
   IF changed<>(hist.manifest->src->>'count')::bigint THEN RAISE EXCEPTION 'Incomplete restore'; END IF;
  END LOOP;
  UPDATE public.world_wipe_history SET restored_at=clock_timestamp(),restored_by=p_actor WHERE backup_id=archive;
  characters:=hist.characters;
  fingerprint:=hist.fingerprint;
 END IF;
 FOREACH src IN ARRAY sources LOOP
  IF src=ANY(registries) THEN
   PERFORM public.world_wipe_registry(src,ns,p_restore IS NULL);
  END IF;
 END LOOP;
 -- Verify actual persisted rows before recording success, including all
 -- service bindings. Fail closed if a newer schema transforms a value.
 IF p_restore IS NOT NULL THEN
  FOREACH src IN ARRAY sources LOOP
   pred:=filters->>src;
   item_json:='to_jsonb(t)';
   IF legacy_items AND src=ns||'.interlude_items' THEN
    EXECUTE format('SELECT EXISTS(SELECT FROM ONLY %s WHERE shadow_minutes IS DISTINCT FROM 0
     OR shadow_tick_ms IS DISTINCT FROM 0)',src) INTO bad;
    IF bad THEN RAISE EXCEPTION 'Unexpected timers on restored legacy items'; END IF;
    item_json:='(to_jsonb(t)-''shadow_minutes''-''shadow_tick_ms'')';
   END IF;
   EXECUTE format('SELECT encode(sha256(coalesce(string_agg(h,''''::bytea ORDER BY h),''''::bytea)),''hex'')
    FROM (SELECT sha256(convert_to(%s::text,''UTF8'')) h FROM ONLY %s t WHERE %s) z',item_json,src,pred)
    INTO digest;
   IF digest IS DISTINCT FROM (hist.manifest->src->>'digest') THEN
    RAISE EXCEPTION 'Restored world mismatch';
   END IF;
  END LOOP;
 END IF;
 -- 083 is installed after 082. Attach the resume hook transactionally
 -- on the first confirmed operation only, never on a preview. An absent
 -- control table or conflicting hook aborts the whole operation.
 IF NOT EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('public.world_session_control')
    AND tgname='wipe_resume_bots' AND tgenabled='O'
    AND tgfoid='public.world_wipe_resume_hook()'::regprocedure) THEN
  EXECUTE 'LOCK TABLE public.world_session_control IN SHARE ROW EXCLUSIVE MODE NOWAIT';
  EXECUTE 'CREATE TRIGGER wipe_resume_bots BEFORE UPDATE OF status ON public.world_session_control
    FOR EACH ROW WHEN (OLD.paused AND NOT NEW.paused AND OLD.status=''queued'' AND NEW.status=''saving''
     AND OLD.action=''resume'' AND NEW.action=''resume'')
    EXECUTE FUNCTION public.world_wipe_resume_hook()';
 END IF;
 -- Recovery also remains paused. Resuming bots is a separate operator action.
 -- Invalidate an expired request only at commit. A late worker uses
 -- request + status='saving' and can no longer publish success.
 EXECUTE 'INSERT INTO public.world_session_control AS c(server_id,paused) VALUES($1,true)
  ON CONFLICT(server_id) DO UPDATE SET paused=true,
   status=CASE WHEN c.status IN (''queued'',''saving'') THEN ''failed'' ELSE c.status END' USING p_id;
 UPDATE public.game_servers SET command_revision=command_revision+1
  WHERE id=p_id AND command_revision=srv.command_revision AND NOT wanted AND runtime_state='offline';
 IF NOT FOUND THEN RAISE EXCEPTION 'World command changed'; END IF;
 IF NOT EXISTS(SELECT FROM pg_locks WHERE locktype='advisory' AND granted
  AND database=(SELECT oid FROM pg_database WHERE datname=current_database())
  AND classid=751006 AND objid=2106 AND objsubid=2 AND mode='ExclusiveLock' AND pid=manager_pid) THEN
  RAISE EXCEPTION 'Supervisor ownership changed';
 END IF;
 RETURN NEXT;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
-- Do not strand an outstanding timer-format archive on a return to 083.
-- Restored histories are immutable audit records, not recovery candidates.
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE public.world_wipe_history IN SHARE MODE;
 IF EXISTS(SELECT FROM public.world_wipe_rows r JOIN public.world_wipe_history h USING(backup_id)
   WHERE h.restored_at IS NULL AND r.source_name IN ('public.interlude_items','world_'||h.world_id||'.interlude_items')
    AND r.payload ?| ARRAY['shadow_minutes','shadow_tick_ms']) THEN
  RAISE EXCEPTION 'Recover timer-format item archives before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
-- Restore the exact 082 definition. Do not stop at 084 with a pending 083 archive.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.world_wipe_locked(p_id integer,p_port integer,p_actor text,p_expected text,p_restore bigint)
RETURNS TABLE(characters bigint,fingerprint text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp
 SET TimeZone='UTC' SET DateStyle='ISO, YMD' SET bytea_output='hex' SET row_security=off AS $$
DECLARE
 ns text := CASE WHEN p_id=1 THEN 'public' ELSE 'world_'||p_id END;
 srv public.game_servers%ROWTYPE;
 hist public.world_wipe_history%ROWTYPE;
 names text[]:=ARRAY['characters','bags','items','quests','profession_vars','classes',
  'tutorial','training','recipes','fishing_championship','fishing_potion','skill_state',
  'raid_timers','dragons','adventure','sin_eaters','clans','members','castles','attackers',
  'cabal','profession_pets','profession_pet_items','profession_pet_skills','shortcuts','warehouse_items',
  'alliances','ally_penalties','ally_crests','macros','academies','academy'];
 sources text[]:='{}';
 rels oid[]:='{}';
 -- Use one scope for preview, archive, deletion and both restore checks.
 shared_names text[]:=ARRAY['public.solo_pickups','public.visible_loot','public.spoil_corpses','public.four_sepulchers'];
 filters jsonb:='{}';
 extra text[]:='{}';
 registries text[]:=ARRAY['public.world_one_trio','public.world_one_starters','public.world_two_starters','public.world_one_qa'];
 src text; tab text; pred text; q text;
 visit_fk oid; rid oid; owner_id oid; n bigint; changed bigint; profile_revision bigint; prior_pause boolean; control_state jsonb;
 digest text; part jsonb; summary jsonb:='{}'; bad boolean;
 i integer; archive bigint; manager_pid integer;
BEGIN
 IF p_id IS NULL OR p_id NOT BETWEEN 1 AND 255 OR p_port IS NULL OR p_port NOT BETWEEN 7777 AND 7781
    OR p_actor IS NULL OR btrim(p_actor)='' OR octet_length(p_actor)>256
    OR pg_is_in_recovery() OR current_setting('transaction_isolation')<>'read committed'
    OR current_setting('session_replication_role')<>'origin'
    OR (p_restore IS NOT NULL AND p_expected IS NOT NULL) THEN
  RAISE EXCEPTION 'Invalid maintenance request';
 END IF;
 -- Lock the same row used by RequestWorld and BootstrapWorld. Require an
 -- explicit stop and a fresh report by an elected supervisor.
 SELECT * INTO STRICT srv FROM public.game_servers WHERE id=p_id AND port=p_port
  -- ListServers uses the legacy online flag only before the first
  -- heartbeat. A missing, future or stale report cannot authorize a wipe.
  AND chronicle='interlude' AND NOT wanted AND runtime_state='offline'
  AND command_revision>0 AND reported_at>clock_timestamp()-interval '15 seconds'
  AND reported_at<=clock_timestamp()
  FOR UPDATE NOWAIT;
 SELECT pid INTO STRICT manager_pid FROM pg_locks WHERE locktype='advisory' AND granted
  AND database=(SELECT oid FROM pg_database WHERE datname=current_database())
  AND classid=751006 AND objid=2106 AND objsubid=2 AND mode='ExclusiveLock' AND pid<>pg_backend_pid();
 IF NOT pg_try_advisory_xact_lock(127836,7776+p_id)
  OR (p_id=1 AND NOT pg_try_advisory_xact_lock(127837,1))
  OR NOT pg_try_advisory_xact_lock(751072,hashtext(ns)) THEN
  RAISE EXCEPTION 'Cannot confirm exclusive world ownership';
 END IF;
 -- FK to game_servers blocks a new assignment, including an in-flight
 -- login. Lock expired rows too, to prevent concurrent renewal.
 PERFORM 1 FROM public.player_sessions WHERE server_id=p_id FOR UPDATE NOWAIT;
 IF EXISTS(SELECT FROM public.player_sessions WHERE server_id=p_id AND expires_at>clock_timestamp()) THEN
  RAISE EXCEPTION 'World sessions remain';
 END IF;
 SELECT revision INTO STRICT profile_revision FROM public.bot_profile WHERE server_id=p_id
  FOR UPDATE NOWAIT;
 -- 083 is installed after this function. Do not silently run without it.
 IF NOT EXISTS(SELECT FROM pg_class WHERE oid=to_regclass('public.world_session_control')
    AND relowner=(SELECT relowner FROM pg_class WHERE oid='public.game_servers'::regclass)
    AND relkind='r' AND NOT relhasrules AND NOT relrowsecurity) THEN
  RAISE EXCEPTION 'Session control unavailable';
 END IF;
 -- Match enqueueWorldAction. Expiry alone is not proof of shutdown:
 -- the worker fence, manager lease, bot locks and exclusive world write
 -- locks are required on both calls. A late completion changes the digest.
 EXECUTE 'SELECT c.paused,to_jsonb(c),
   (c.status=''queued'' AND c.requested_at>clock_timestamp()-interval ''15 seconds'') OR
   (c.status=''saving'' AND c.requested_at>clock_timestamp()-interval ''2 minutes'')
   FROM public.world_session_control c WHERE c.server_id=$1 FOR UPDATE NOWAIT'
  INTO prior_pause,control_state,bad USING p_id;
 IF bad THEN RAISE EXCEPTION 'World control pending'; END IF;
 IF to_regclass('public.local_bot_runtime') IS NOT NULL THEN
  EXECUTE 'SELECT EXISTS(SELECT FROM public.local_bot_runtime WHERE world=$1 AND (active<>0 OR state<>''off''))'
   INTO bad USING p_id;
  IF bad THEN RAISE EXCEPTION 'Bots not stopped'; END IF;
 END IF;
 IF to_regclass('public.local_loot_journal') IS NOT NULL THEN
  IF NOT pg_try_advisory_xact_lock(127836,6101) THEN RAISE EXCEPTION 'Loot replay active'; END IF;
  EXECUTE 'SELECT EXISTS(SELECT FROM public.local_loot_journal WHERE delivered_at IS NULL)' INTO bad;
  IF bad THEN RAISE EXCEPTION 'Unscoped loot replay pending'; END IF;
 END IF;
 IF p_restore IS NOT NULL THEN
  SELECT * INTO STRICT hist FROM public.world_wipe_history WHERE backup_id=p_restore AND world_id=p_id
   AND revision+1=srv.command_revision AND restored_at IS NULL FOR UPDATE NOWAIT;
 END IF;

 -- Explicit parent-first order. Unknown tables, unexpected cascades,
 -- partitions, rewrite rules and untrusted owners must never be adopted.
 SELECT relowner INTO STRICT owner_id FROM pg_class WHERE oid='public.interlude_characters'::regclass;
 FOREACH tab IN ARRAY names LOOP
  sources:=array_append(sources,format('%I.interlude_%s',ns,tab));
 END LOOP;
 IF p_id=1 THEN
  sources:=sources||ARRAY['public.bot_market_prices','public.bot_olympiad',
   'public.bot_errands','public.bot_clan_issues','public.bot_aid_memory'];
  extra:=ARRAY['local_bot_relations','world_one_trio','world_one_starters','world_one_qa'];
 ELSIF p_id=2 THEN
  extra:=ARRAY['world_two_starters'];
 END IF;
 FOREACH tab IN ARRAY extra LOOP
  IF to_regclass('public.'||tab) IS NOT NULL THEN sources:=array_append(sources,'public.'||tab); END IF;
 END LOOP;
 sources:=sources||shared_names;
 FOREACH src IN ARRAY sources LOOP
  rid:=src::regclass;
  IF NOT EXISTS(SELECT FROM pg_class WHERE oid=rid AND relkind='r' AND relowner=owner_id
    AND NOT relispartition AND NOT relhasrules AND NOT relrowsecurity AND relpersistence='p') THEN
   RAISE EXCEPTION 'Unsupported world relation %',src;
  END IF;
  IF src=ANY(shared_names) THEN
   filters:=filters||jsonb_build_object(src,CASE WHEN src='public.four_sepulchers'
    THEN format('server_id=%s',p_id) ELSE format('world_name=%L',ns) END);
   EXECUTE format('LOCK TABLE ONLY %s IN ROW EXCLUSIVE MODE NOWAIT',src);
   IF NOT EXISTS(SELECT FROM pg_trigger WHERE tgrelid=rid AND tgname='wipe_guard'
    AND tgfoid='public.world_wipe_guard()'::regprocedure AND tgenabled='O') THEN
    RAISE EXCEPTION 'Missing world guard';
   END IF;
  ELSE
   filters:=filters||jsonb_build_object(src,'true');
   EXECUTE format('LOCK TABLE ONLY %s IN SHARE ROW EXCLUSIVE MODE NOWAIT',src);
  END IF;
  IF src::regclass::oid<>rid THEN RAISE EXCEPTION 'World relation changed'; END IF;
  rels:=array_append(rels,rid);
 END LOOP;
 -- Only the validated visit-to-server key may cross into the directory.
 SELECT oid INTO STRICT visit_fk FROM pg_constraint
 WHERE contype='f' AND convalidated AND conrelid='public.four_sepulchers'::regclass
  AND confrelid='public.game_servers'::regclass
  AND conkey=ARRAY[(SELECT attnum FROM pg_attribute WHERE attrelid='public.four_sepulchers'::regclass AND attname='server_id')]
  AND confkey=ARRAY[(SELECT attnum FROM pg_attribute WHERE attrelid='public.game_servers'::regclass AND attname='id')];
 IF EXISTS(SELECT FROM pg_class WHERE relnamespace=ns::regnamespace
   AND relkind IN ('r','p','f') AND starts_with(relname,'interlude_')
   AND relname<>'interlude_gm_events' AND NOT oid=ANY(rels))
  OR EXISTS(SELECT FROM pg_inherits WHERE inhparent=ANY(rels) OR inhrelid=ANY(rels))
  OR EXISTS(SELECT FROM pg_trigger WHERE tgrelid=ANY(rels) AND NOT tgisinternal
    AND tgfoid<>'public.world_wipe_guard()'::regprocedure)
  OR EXISTS(SELECT FROM pg_constraint WHERE contype='f' AND (
    (confrelid=ANY(rels) AND (NOT conrelid=ANY(rels) OR conrelid=ANY(ARRAY[
     'public.solo_pickups'::regclass::oid,'public.spoil_corpses'::regclass::oid,
     'public.visible_loot'::regclass::oid,'public.four_sepulchers'::regclass::oid])))
    OR (conrelid=ANY(rels) AND (NOT convalidated OR
      (NOT confrelid=ANY(rels) AND confrelid<>'public.player_accounts'::regclass AND oid<>visit_fk))))) THEN
  RAISE EXCEPTION 'Unrecognized world dependency';
 END IF;

 -- Compute the multiset digest in PostgreSQL. Only the count and aggregate
 -- hash leave the database. Per-row hashes preserve duplicate rows.
 characters:=0;
 FOREACH src IN ARRAY sources LOOP
  pred:=filters->>src;
  q:=format('SELECT count(*),encode(sha256(coalesce(string_agg(h,''''::bytea ORDER BY h),''''::bytea)),''hex'')
    FROM (SELECT sha256(convert_to(to_jsonb(t)::text,''UTF8'')) h FROM ONLY %s t WHERE %s) z',src,pred);
  EXECUTE q INTO n,digest;
  IF src=sources[1] THEN characters:=n; END IF;
  IF src=ANY(registries) THEN
   PERFORM public.world_wipe_registry(src,ns,p_restore IS NOT NULL);
   IF p_restore IS NOT NULL AND n IS DISTINCT FROM (hist.manifest->src->>'count')::bigint THEN
    RAISE EXCEPTION 'Registry size changed';
   END IF;
  ELSIF src=ns||'.interlude_fishing_championship' THEN
   IF n<>1 THEN RAISE EXCEPTION 'Missing championship singleton'; END IF;
   IF p_restore IS NOT NULL THEN
    EXECUTE format('SELECT standings<>''{}''::jsonb FROM %s',src) INTO bad;
    IF bad THEN RAISE EXCEPTION 'New championship results'; END IF;
   END IF;
  ELSIF p_restore IS NOT NULL AND n<>0 THEN
   RAISE EXCEPTION 'Cannot replace new world data';
  END IF;
  part:=jsonb_build_object('count',n,'digest',digest,'oid',src::regclass::oid::bigint);
  summary:=summary||jsonb_build_object(src,part);
 END LOOP;
 fingerprint:=encode(sha256(convert_to(jsonb_build_array(current_database(),p_id,srv.name,p_port,
  srv.address,srv.command_revision,profile_revision,prior_pause,control_state,p_actor,summary)::text,'UTF8')),'hex');
 IF p_expected IS NULL AND p_restore IS NULL THEN
  RETURN NEXT;
  RETURN;
 END IF;
 IF p_restore IS NULL THEN
  IF p_expected IS DISTINCT FROM fingerprint THEN RAISE EXCEPTION 'World preview expired'; END IF;
  IF EXISTS(SELECT FROM public.world_wipe_history WHERE world_id=p_id AND revision=srv.command_revision-1
     AND restored_at IS NULL) THEN RAISE EXCEPTION 'Previous wipe still recoverable'; END IF;
  INSERT INTO public.world_wipe_history(world_id,revision,operator_name,characters,fingerprint,manifest,previous_pause)
   VALUES(p_id,srv.command_revision,p_actor,characters,fingerprint,summary,prior_pause)
   RETURNING backup_id INTO archive;
 ELSE
  archive:=hist.backup_id;
  IF (SELECT count(*) FROM jsonb_object_keys(hist.manifest))<>cardinality(sources) THEN
   RAISE EXCEPTION 'Backup layout changed';
  END IF;
 END IF;

 -- Verify exact round-trip through each actual composite type, both when
 -- making the backup and again before recovery. Never trust a row count alone.
 FOREACH src IN ARRAY sources LOOP
  pred:=filters->>src;
  IF p_restore IS NULL THEN
   EXECUTE format('INSERT INTO public.world_wipe_rows(backup_id,source_name,payload)
    SELECT $1,$2,to_jsonb(t) FROM ONLY %s t WHERE %s',src,pred) USING archive,src;
   part:=summary->src;
  ELSE
   part:=hist.manifest->src;
  END IF;
  EXECUTE format('SELECT count(*),encode(sha256(coalesce(string_agg(h,''''::bytea ORDER BY h),''''::bytea)),''hex'')
   FROM (SELECT sha256(convert_to(to_jsonb(t)::text,''UTF8'')) h FROM public.world_wipe_rows b
    CROSS JOIN LATERAL jsonb_populate_record(NULL::%s,b.payload) t
    WHERE b.backup_id=$1 AND b.source_name=$2 AND %s) z',src,pred)
   INTO n,digest USING archive,src;
  IF part IS DISTINCT FROM jsonb_build_object('count',n,'digest',digest,'oid',src::regclass::oid::bigint)
    OR n<>(SELECT count(*) FROM public.world_wipe_rows WHERE backup_id=archive AND source_name=src) THEN
   RAISE EXCEPTION 'Backup verification failed for %',src;
  END IF;
 END LOOP;

 IF p_restore IS NULL THEN
  FOR i IN REVERSE cardinality(sources)..1 LOOP
   src:=sources[i];
   pred:=filters->>src;
   IF src='public.world_one_qa' THEN
    CONTINUE; -- ON DELETE SET NULL, followed by verification below.
   ELSIF src=ANY(registries) THEN
    EXECUTE format('UPDATE ONLY %s SET actor=NULL',src);
   ELSE
    EXECUTE format('DELETE FROM ONLY %s WHERE %s',src,pred);
   END IF;
   GET DIAGNOSTICS changed=ROW_COUNT;
   IF changed<>(summary->src->>'count')::bigint THEN RAISE EXCEPTION 'Unexpected cascade'; END IF;
  END LOOP;
  EXECUTE format('INSERT INTO %I.interlude_fishing_championship(singleton,standings) VALUES(true,''{}'')',ns);
 ELSE
  EXECUTE format('DELETE FROM ONLY %I.interlude_fishing_championship',ns);
  FOREACH src IN ARRAY sources LOOP
   IF src=ANY(registries) THEN
    EXECUTE format('UPDATE ONLY %s r SET actor=(b.payload->>''actor'')::integer
     FROM public.world_wipe_rows b WHERE b.backup_id=$1 AND b.source_name=$2
     AND (to_jsonb(r)-''actor'')=(b.payload-''actor'')',src) USING archive,src;
   ELSE
    EXECUTE format('INSERT INTO %s OVERRIDING SYSTEM VALUE SELECT t.* FROM public.world_wipe_rows b
    CROSS JOIN LATERAL jsonb_populate_record(NULL::%s,b.payload) t WHERE b.backup_id=$1 AND b.source_name=$2',src,src)
    USING archive,src;
   END IF;
   GET DIAGNOSTICS changed=ROW_COUNT;
   IF changed<>(hist.manifest->src->>'count')::bigint THEN RAISE EXCEPTION 'Incomplete restore'; END IF;
  END LOOP;
  UPDATE public.world_wipe_history SET restored_at=clock_timestamp(),restored_by=p_actor WHERE backup_id=archive;
  characters:=hist.characters;
  fingerprint:=hist.fingerprint;
 END IF;
 FOREACH src IN ARRAY sources LOOP
  IF src=ANY(registries) THEN
   PERFORM public.world_wipe_registry(src,ns,p_restore IS NULL);
  END IF;
 END LOOP;
 -- Verify actual persisted rows before recording success, including all
 -- service bindings. Fail closed if a newer schema transforms a value.
 IF p_restore IS NOT NULL THEN
  FOREACH src IN ARRAY sources LOOP
   pred:=filters->>src;
   EXECUTE format('SELECT encode(sha256(coalesce(string_agg(h,''''::bytea ORDER BY h),''''::bytea)),''hex'')
    FROM (SELECT sha256(convert_to(to_jsonb(t)::text,''UTF8'')) h FROM ONLY %s t WHERE %s) z',src,pred)
    INTO digest;
   IF digest IS DISTINCT FROM (hist.manifest->src->>'digest') THEN
    RAISE EXCEPTION 'Restored world mismatch';
   END IF;
  END LOOP;
 END IF;
 -- 083 is installed after 082. Attach the resume hook transactionally
 -- on the first confirmed operation only, never on a preview. An absent
 -- control table or conflicting hook aborts the whole operation.
 IF NOT EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('public.world_session_control')
    AND tgname='wipe_resume_bots' AND tgenabled='O'
    AND tgfoid='public.world_wipe_resume_hook()'::regprocedure) THEN
  EXECUTE 'LOCK TABLE public.world_session_control IN SHARE ROW EXCLUSIVE MODE NOWAIT';
  EXECUTE 'CREATE TRIGGER wipe_resume_bots BEFORE UPDATE OF status ON public.world_session_control
    FOR EACH ROW WHEN (OLD.paused AND NOT NEW.paused AND OLD.status=''queued'' AND NEW.status=''saving''
     AND OLD.action=''resume'' AND NEW.action=''resume'')
    EXECUTE FUNCTION public.world_wipe_resume_hook()';
 END IF;
 -- Recovery also remains paused. Resuming bots is a separate operator action.
 -- Invalidate an expired request only at commit. A late worker uses
 -- request + status='saving' and can no longer publish success.
 EXECUTE 'INSERT INTO public.world_session_control AS c(server_id,paused) VALUES($1,true)
  ON CONFLICT(server_id) DO UPDATE SET paused=true,
   status=CASE WHEN c.status IN (''queued'',''saving'') THEN ''failed'' ELSE c.status END' USING p_id;
 UPDATE public.game_servers SET command_revision=command_revision+1
  WHERE id=p_id AND command_revision=srv.command_revision AND NOT wanted AND runtime_state='offline';
 IF NOT FOUND THEN RAISE EXCEPTION 'World command changed'; END IF;
 IF NOT EXISTS(SELECT FROM pg_locks WHERE locktype='advisory' AND granted
  AND database=(SELECT oid FROM pg_database WHERE datname=current_database())
  AND classid=751006 AND objid=2106 AND objsubid=2 AND mode='ExclusiveLock' AND pid=manager_pid) THEN
  RAISE EXCEPTION 'Supervisor ownership changed';
 END IF;
 RETURN NEXT;
END $$;
-- +goose StatementEnd
