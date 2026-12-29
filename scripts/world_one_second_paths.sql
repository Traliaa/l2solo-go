-- Owner only. Run after installing the trio and expanded population.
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
CREATE OR REPLACE VIEW public.world_one_population_ready AS
 SELECT slot::integer,username,actor,name,0 AS starter,0 AS first_class,2 AS career_version,true AS extended_paths,true AS third_paths,true AS noble_paths,true AS arena_paths FROM public.world_one_trio_ready
 UNION ALL
 SELECT t.slot,t.username,t.actor,t.name,t.starter,c.class_id,2,true,true,true,true
 FROM public.world_one_starters t JOIN public.player_accounts a USING(username)
 JOIN public.interlude_characters c ON c.object_id=t.actor AND c.owner_name=t.username AND c.name=t.name
 WHERE a.disabled AND a.password_hash='!disabled-world-one-starter!' AND c.slot=0 AND (c.class_id=t.starter OR (t.starter,c.class_id) IN ((0,4),(0,5),(0,6),(10,11),(10,12),(10,13),(10,14),(10,15),(10,16),(10,17),(18,19),(18,20),(18,21),(18,22),(18,23),(18,24),(31,32),(31,33),(31,34),(31,35),(31,36),(31,37),(44,45),(44,46),(53,56),(53,57),(0,90),(0,91),(10,94),(10,95),(10,96),(10,97),(10,98),(18,99),(18,100),(18,101),(18,102),(31,106),(31,107),(31,108),(31,109),(44,113),(53,118)) OR EXISTS (
   SELECT FROM public.interlude_classes b JOIN public.interlude_classes sub USING(character_id)
   WHERE b.character_id=t.actor AND b.slot=0 AND NOT b.active AND sub.slot=1 AND sub.active AND sub.class_id=c.class_id
   AND sub.class_id IN (5,6,12,13,16,17,55)
   AND (t.starter,b.class_id) IN ((0,5),(0,6),(0,90),(0,91),(10,12),(10,13),(10,14),(10,16),(10,17),(10,94),(10,95),(10,96),(10,97),(10,98),(18,99),(18,100),(18,101),(18,102),(31,106),(31,107),(31,108),(31,109),(44,113),(53,57),(53,118))))
 AND NOT EXISTS(SELECT FROM public.interlude_characters x WHERE x.owner_name=t.username AND x.object_id<>t.actor)
 AND NOT EXISTS(SELECT FROM public.player_sessions x WHERE x.username=t.username)
 AND NOT EXISTS(SELECT FROM public.player_identities x WHERE x.username=t.username)
 AND NOT EXISTS(SELECT FROM public.interlude_gm_events x WHERE x.character_id=t.actor AND x.enabled);
COMMIT;
