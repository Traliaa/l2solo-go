-- Owner only, after world_one_population.sql. No character changes.
BEGIN;
SET LOCAL search_path=pg_catalog,public;
SET LOCAL lock_timeout='3s';
CREATE OR REPLACE VIEW public.world_one_population_ready AS
 SELECT slot::integer,username,actor,name,0 AS starter,0 AS first_class FROM public.world_one_trio_ready
 UNION ALL
 SELECT t.slot,t.username,t.actor,t.name,t.starter,c.class_id
 FROM public.world_one_starters t JOIN public.player_accounts a USING(username)
 JOIN public.interlude_characters c ON c.object_id=t.actor AND c.owner_name=t.username AND c.name=t.name
 WHERE a.disabled AND a.password_hash='!disabled-world-one-starter!' AND c.slot=0 AND (c.class_id=t.starter OR (t.starter,c.class_id) IN ((0,4),(10,11),(18,19),(31,32),(44,45),(53,56)))
 AND NOT EXISTS(SELECT FROM public.interlude_characters x WHERE x.owner_name=t.username AND x.object_id<>t.actor)
 AND NOT EXISTS(SELECT FROM public.player_sessions x WHERE x.username=t.username)
 AND NOT EXISTS(SELECT FROM public.player_identities x WHERE x.username=t.username)
 AND NOT EXISTS(SELECT FROM public.interlude_gm_events x WHERE x.character_id=t.actor AND x.enabled);
COMMIT;
