-- +goose Up
SET LOCAL lock_timeout='3s';

-- Operator-only recovery data. Never restart character/item sequences: existing
-- GM history, caches and audit references must not identify a future player.
CREATE TABLE public.world_wipe_history (
 backup_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 world_id integer NOT NULL,
 revision bigint NOT NULL,
 operator_name text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 characters bigint NOT NULL,
 fingerprint text NOT NULL,
 manifest jsonb NOT NULL,
 previous_pause boolean,
 restored_at timestamptz,
 restored_by text,
 UNIQUE(world_id,revision)
);
CREATE TABLE public.world_wipe_rows (
 backup_id bigint NOT NULL REFERENCES public.world_wipe_history,
 source_name text NOT NULL,
 payload jsonb NOT NULL
);
CREATE INDEX world_wipe_source ON public.world_wipe_rows(backup_id,source_name);
REVOKE ALL ON public.world_wipe_rows,public.world_wipe_history FROM PUBLIC;

-- Fence only writers for the selected world. A relation lock on the shared
-- ground and visit tables would stall unrelated worlds. Existing writers finish first
-- or cause an immediate refusal. Updates moving a row must fence both sides.
-- +goose StatementBegin
CREATE FUNCTION public.world_wipe_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE ns text;
BEGIN
 IF TG_OP<>'INSERT' THEN
  IF TG_RELID='public.four_sepulchers'::regclass THEN
   ns:=CASE WHEN OLD.server_id=1 THEN 'public' ELSE 'world_'||OLD.server_id END;
  ELSE
   ns:=OLD.world_name;
  END IF;
  IF NOT pg_try_advisory_xact_lock_shared(751072,hashtext(ns)) THEN
   RAISE EXCEPTION 'World under maintenance';
  END IF;
 END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 IF TG_RELID='public.four_sepulchers'::regclass THEN
  ns:=CASE WHEN NEW.server_id=1 THEN 'public' ELSE 'world_'||NEW.server_id END;
 ELSE
  ns:=NEW.world_name;
 END IF;
 IF NOT pg_try_advisory_xact_lock_shared(751072,hashtext(ns)) THEN
  RAISE EXCEPTION 'World under maintenance';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.world_wipe_guard() FROM PUBLIC;
CREATE TRIGGER wipe_guard BEFORE INSERT OR UPDATE OR DELETE ON public.four_sepulchers
 FOR EACH ROW EXECUTE FUNCTION public.world_wipe_guard();
CREATE TRIGGER wipe_guard BEFORE INSERT OR UPDATE OR DELETE ON public.visible_loot
 FOR EACH ROW EXECUTE FUNCTION public.world_wipe_guard();
CREATE TRIGGER wipe_guard BEFORE INSERT OR UPDATE OR DELETE ON public.solo_pickups
 FOR EACH ROW EXECUTE FUNCTION public.world_wipe_guard();
CREATE TRIGGER wipe_guard BEFORE INSERT OR UPDATE OR DELETE ON public.spoil_corpses
 FOR EACH ROW EXECUTE FUNCTION public.world_wipe_guard();

-- Keep service-account slots reserved across a wipe. Their existing actor
-- FKs remain in force. QA already has a nullable ON DELETE SET NULL FK.
ALTER TABLE IF EXISTS public.world_one_trio ALTER COLUMN actor DROP NOT NULL;
ALTER TABLE IF EXISTS public.world_one_starters ALTER COLUMN actor DROP NOT NULL;
ALTER TABLE IF EXISTS public.world_two_starters ALTER COLUMN actor DROP NOT NULL;

-- Only fixed registry names supplied by the private maintenance functions.
-- +goose StatementBegin
CREATE FUNCTION public.world_wipe_registry(src text,ns text,unbound boolean) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 n bigint; bound bigint; trusted bigint; marker text; prefix text;
BEGIN
 CASE src
 WHEN 'public.world_one_qa' THEN marker:='!qa-world-one-v1!'; prefix:='';
 WHEN 'public.world_one_trio' THEN marker:='!disabled-world-one-trio!'; prefix:='world1_trio_';
 WHEN 'public.world_one_starters' THEN marker:='!disabled-world-one-starter!'; prefix:='w1_starter_';
 WHEN 'public.world_two_starters' THEN marker:='!disabled-world-two-starter!'; prefix:='w2_starter_';
 ELSE RAISE EXCEPTION 'Unsupported registry';
 END CASE;
 IF ns IS DISTINCT FROM (CASE WHEN src='public.world_two_starters' THEN 'world_2' ELSE 'public' END)
  OR NOT EXISTS(SELECT FROM pg_constraint k JOIN pg_attribute a ON a.attrelid=k.conrelid
   AND k.conkey=ARRAY[a.attnum] AND a.attname='actor' AND NOT a.attnotnull
   WHERE k.contype='f' AND k.conrelid=src::regclass AND k.confrelid=(ns||'.interlude_characters')::regclass
    AND (src<>'public.world_one_qa' OR k.confdeltype='n')) THEN
  RAISE EXCEPTION 'Invalid registry schema';
 END IF;
 EXECUTE format('SELECT count(*),count(r.actor),count(*) FILTER(WHERE a.disabled AND
  CASE WHEN $1='''' THEN a.password_hash=$2||r.username ELSE r.username=$1||r.slot AND a.password_hash=$2 END
  AND NOT EXISTS(SELECT FROM public.player_sessions s WHERE s.username=r.username)
  AND NOT EXISTS(SELECT FROM public.player_identities u WHERE u.username=r.username)
  AND NOT EXISTS(SELECT FROM %I.interlude_characters c WHERE c.owner_name=r.username AND c.object_id IS DISTINCT FROM r.actor)
  AND (r.actor IS NULL OR EXISTS(SELECT FROM %I.interlude_characters c WHERE c.object_id=r.actor
   AND c.owner_name=r.username AND c.name=r.name AND c.slot=0)))
  FROM %s r LEFT JOIN public.player_accounts a USING(username)',ns,ns,src)
  INTO n,bound,trusted USING prefix,marker;
 IF trusted<>n OR bound NOT IN (0,n) OR (unbound AND bound<>0)
    OR (src='public.world_one_trio' AND n<>3) THEN RAISE EXCEPTION 'Inconsistent service identities'; END IF;
 IF src='public.world_one_qa' THEN
  EXECUTE 'SELECT count(*) FROM public.world_one_qa JOIN (VALUES
   (1,''qa_human_1'',''QAHuman1'',0),(2,''qa_elf_1'',''QAElf1'',18),
   (3,''qa_darkelf_1'',''QADarkElf1'',31),(4,''qa_orc_1'',''QAOrc1'',44),
   (5,''qa_dwarf_1'',''QADwarf1'',53)) AS expected(slot,username,name,starter)
   USING(slot,username,name,starter)' INTO trusted;
  IF n<>5 OR trusted<>5 THEN RAISE EXCEPTION 'Invalid QA roster'; END IF;
 END IF;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.world_wipe_registry(text,text,boolean) FROM PUBLIC;

-- Private implementation. Restore is deliberately unavailable to the panel.
-- p_restore is a backup_id, usable once, before the next start or command.
-- +goose StatementBegin
CREATE FUNCTION public.world_wipe_locked(p_id integer,p_port integer,p_actor text,p_expected text,p_restore bigint)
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
REVOKE ALL ON FUNCTION public.world_wipe_locked(integer,integer,text,text,bigint) FROM PUBLIC;

-- +goose StatementBegin
CREATE FUNCTION public.world_wipe(p_id integer,p_port integer,p_actor text,p_expected text)
RETURNS TABLE(characters bigint,fingerprint text)
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
 SELECT * FROM public.world_wipe_locked(p_id,p_port,p_actor,p_expected,NULL)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.world_wipe(integer,integer,text,text) FROM PUBLIC;
-- Operator opt-in after 082 and 083: scripts/world_wipe_install.py.
-- Use --revoke to remove access. No direct helper or archive grant.
-- Recovery is an explicit owner operation using world_wipe_locked with
-- (world_id, port, operator_name, NULL, backup_id), under the same worker
-- fence, before the next start or command. Inspect history after a lost
-- commit acknowledgement. Retain the schema when reverting the application.

-- Call only from the explicit resume transaction in 083, while still
-- paused. Reuse trusted, disabled service identities, never an old character.
-- No login hook, startup job, QA provisioning or read of archived progression.
-- +goose StatementBegin
CREATE FUNCTION public.world_wipe_resume_bots(p_id integer) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp SET row_security=off AS $$
DECLARE
 ns text; registries text[]; src text; r record; fresh integer; created integer:=0;
 paused_now boolean; x integer; y integer; z integer; gender integer; hair integer;
BEGIN
 IF p_id IS NULL OR p_id NOT IN (1,2) THEN RETURN 0; END IF;
 IF NOT EXISTS(SELECT FROM public.world_wipe_history WHERE world_id=p_id AND restored_at IS NULL)
  THEN RETURN 0; END IF;
 SELECT CASE WHEN p_id=1 THEN 'public' ELSE 'world_2' END INTO STRICT ns
  FROM public.game_servers WHERE id=p_id AND chronicle='interlude' FOR UPDATE NOWAIT;
 EXECUTE 'SELECT paused FROM public.world_session_control WHERE server_id=$1 FOR UPDATE NOWAIT'
  INTO paused_now USING p_id;
 IF paused_now IS DISTINCT FROM true THEN RAISE EXCEPTION 'Pause required'; END IF;
 -- 083 checks the enabled profile before explicit resume. Keep it locked.
 PERFORM 1 FROM public.bot_profile WHERE server_id=p_id FOR UPDATE NOWAIT;
 IF NOT FOUND THEN RAISE EXCEPTION 'Missing population profile'; END IF;
 registries:=CASE WHEN p_id=1 THEN ARRAY['public.world_one_trio','public.world_one_starters']
  ELSE ARRAY['public.world_two_starters'] END;
 FOREACH src IN ARRAY registries LOOP
  IF to_regclass(src) IS NULL THEN CONTINUE; END IF;
  EXECUTE format('LOCK TABLE ONLY %s IN SHARE ROW EXCLUSIVE MODE NOWAIT',src);
  IF EXISTS(SELECT FROM pg_class WHERE oid IN (src::regclass,(ns||'.interlude_characters')::regclass)
    AND (relowner<>(SELECT relowner FROM pg_class WHERE oid='public.interlude_characters'::regclass)
    OR relkind<>'r' OR relhasrules OR relrowsecurity)) THEN RAISE EXCEPTION 'Unsafe bot tables'; END IF;
  EXECUTE format('SELECT EXISTS(SELECT FROM ONLY %s WHERE actor IS NULL)',src) INTO paused_now;
  IF NOT paused_now THEN CONTINUE; END IF;
  PERFORM public.world_wipe_registry(src,ns,true);
  -- The trio stores smallint slots. Keep one record type across cached plans.
  FOR r IN EXECUTE format('SELECT slot::integer AS slot,username,name,(%s)::integer AS starter FROM ONLY %s WHERE actor IS NULL ORDER BY slot',
    CASE WHEN src='public.world_one_trio' THEN 'CASE WHEN mixed THEN 10 ELSE 0 END' ELSE 'starter' END,src)
  LOOP
   IF src='public.world_one_trio' THEN
    x:=(ARRAY[-71322,-71354,-71386])[r.slot]; y:=(ARRAY[258267,258299,258267])[r.slot]; z:=-3104;
    gender:=r.slot%2; hair:=r.slot;
   ELSE
    SELECT v.x,v.y,v.z INTO STRICT x,y,z FROM (VALUES
     (0,-71338,258271,-3104),(10,-90875,248162,-3570),(18,46045,41251,-3440),
     (31,28295,11063,-4224),(44,-56733,-113459,-690),(53,108644,-173947,-400)
    ) AS v(starter,x,y,z) WHERE v.starter=r.starter;
    gender:=(r.slot/3)%2; hair:=r.slot%4;
   END IF;
   EXECUTE format('INSERT INTO %I.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
    VALUES($1,0,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING object_id',ns)
    INTO STRICT fresh USING r.username,r.name,r.starter,gender,hair,
     CASE WHEN src='public.world_one_trio' THEN 0 ELSE (r.slot/4)%4 END,
     CASE WHEN src='public.world_one_trio' THEN 0 ELSE r.slot%3 END,x,y,z;
   EXECUTE format('UPDATE ONLY %s SET actor=$1 WHERE slot=$2 AND actor IS NULL RETURNING actor',src)
    INTO STRICT fresh USING fresh,r.slot;
   created:=created+1;
  END LOOP;
  PERFORM public.world_wipe_registry(src,ns,false);
 END LOOP;
 RETURN created;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.world_wipe_resume_bots(integer) FROM PUBLIC;

-- +goose StatementBegin
CREATE FUNCTION public.world_wipe_resume_hook() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF TG_RELID<>'public.world_session_control'::regclass OR NEW.server_id<>OLD.server_id
    OR NEW.request IS DISTINCT FROM OLD.request OR NEW.revision IS DISTINCT FROM OLD.revision
    OR NOT EXISTS(SELECT FROM public.game_servers WHERE id=NEW.server_id AND wanted
     AND runtime_state='online' AND command_revision=NEW.revision AND chronicle='interlude') THEN
  RAISE EXCEPTION 'Unconfirmed resume';
 END IF;
 PERFORM public.world_wipe_resume_bots(NEW.server_id);
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.world_wipe_resume_hook() FROM PUBLIC;

-- Do not inherit application access through owner default privileges.
-- +goose StatementBegin
DO $$
DECLARE r text;
BEGIN
 FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('soloapp','sologin','l2solo_web','l2solo_game') LOOP
  EXECUTE format('REVOKE ALL ON public.world_wipe_history,public.world_wipe_rows FROM %I',r);
  EXECUTE format('REVOKE ALL ON FUNCTION
    public.world_wipe_registry(text,text,boolean),
    public.world_wipe_locked(integer,integer,text,text,bigint),
    public.world_wipe(integer,integer,text,text),
    public.world_wipe_resume_bots(integer),
    public.world_wipe_resume_hook(),
    public.world_wipe_guard() FROM %I',r);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE public.world_wipe_history IN ACCESS EXCLUSIVE MODE;
 IF EXISTS(SELECT FROM public.world_wipe_history) THEN
  RAISE EXCEPTION 'Preserve world recovery data and operator history';
 END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION public.world_wipe(integer,integer,text,text);
DROP FUNCTION public.world_wipe_locked(integer,integer,text,text,bigint);
DROP FUNCTION public.world_wipe_resume_hook();
DROP FUNCTION public.world_wipe_resume_bots(integer);
DROP FUNCTION public.world_wipe_registry(text,text,boolean);
ALTER TABLE IF EXISTS public.world_one_trio ALTER COLUMN actor SET NOT NULL;
ALTER TABLE IF EXISTS public.world_one_starters ALTER COLUMN actor SET NOT NULL;
ALTER TABLE IF EXISTS public.world_two_starters ALTER COLUMN actor SET NOT NULL;
DROP TRIGGER wipe_guard ON public.four_sepulchers;
DROP TRIGGER wipe_guard ON public.visible_loot;
DROP TRIGGER wipe_guard ON public.solo_pickups;
DROP TRIGGER wipe_guard ON public.spoil_corpses;
DROP FUNCTION public.world_wipe_guard();
DROP TABLE public.world_wipe_rows;
DROP TABLE public.world_wipe_history;
