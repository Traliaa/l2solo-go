-- Owner only, after world_one_trio.sql. No character or account changes.
BEGIN;
SET LOCAL search_path=pg_catalog,public;
SET LOCAL lock_timeout='3s';
ALTER TABLE public.world_one_trio ADD COLUMN IF NOT EXISTS mixed boolean NOT NULL DEFAULT false;
CREATE OR REPLACE VIEW public.world_one_trio_ready AS
 SELECT t.slot,t.username,t.actor,t.name,c.class_id AS profession,2 AS career_version,true AS third_paths
 FROM public.world_one_trio t JOIN public.player_accounts a USING(username)
 JOIN public.interlude_characters c ON c.object_id=t.actor AND c.owner_name=t.username AND c.name=t.name
 WHERE a.disabled AND a.password_hash='!disabled-world-one-trio!' AND c.slot=0
 AND ((NOT t.mixed AND (c.class_id=0 OR t.slot=1 AND c.class_id IN (4,5,90))) OR (t.mixed AND t.slot IN (2,3) AND
      (c.class_id=10 OR t.slot=2 AND c.class_id IN (11,12,94) OR t.slot=3 AND c.class_id IN (15,16,97))))
 AND NOT EXISTS(SELECT FROM public.interlude_characters x WHERE x.owner_name=t.username AND x.object_id<>t.actor)
 AND NOT EXISTS(SELECT FROM public.player_sessions x WHERE x.username=t.username)
 AND NOT EXISTS(SELECT FROM public.player_identities x WHERE x.username=t.username)
 AND NOT EXISTS(SELECT FROM public.interlude_gm_events x WHERE x.character_id=t.actor AND x.enabled);
COMMIT;
