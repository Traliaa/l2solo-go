-- Run once as l2solo_owner after world_one_trio.sql. No existing player is adopted.
-- Optional, only at installation on a NEW registry: SET l2solo.nine_starters='on';
-- The installed view records the policy. Allocator sessions cannot switch it.
BEGIN;
SET LOCAL search_path=pg_catalog,public;
SET LOCAL lock_timeout='3s';
ALTER TABLE public.local_bot_runtime DROP CONSTRAINT local_bot_runtime_active_check,
 ADD CONSTRAINT population_active CHECK(active BETWEEN 0 AND 3000);
CREATE TABLE public.world_one_starters(
 slot integer PRIMARY KEY CHECK(slot BETWEEN 4 AND 3000),
 username text UNIQUE NOT NULL REFERENCES public.player_accounts(username),
 actor integer UNIQUE NOT NULL REFERENCES public.interlude_characters(object_id),
 name text UNIQUE NOT NULL, starter integer NOT NULL
);
ALTER TABLE public.player_accounts ADD CONSTRAINT world_one_starter_disabled
 CHECK(username !~ '^w1_starter_[0-9]+$' OR (disabled AND password_hash='!disabled-world-one-starter!'));
-- Fail the installation on namespace collisions rather than locking a player out.
CREATE VIEW public.world_one_population_ready AS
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
DO $install$
BEGIN
 IF current_setting('l2solo.nine_starters',true)='on' THEN
  -- The six-class wipe/reseed procedure cannot yet restore all nine starts.
  -- Block unbinding even if an older schema subsequently drops NOT NULL.
  ALTER TABLE public.world_one_starters ADD CONSTRAINT nine_starters_bound CHECK(actor IS NOT NULL);
  CREATE OR REPLACE VIEW public.world_one_population_ready AS
   SELECT slot::integer,username,actor,name,0 AS starter,0 AS first_class,2 AS career_version,
          true AS extended_paths,true AS third_paths,true AS noble_paths,true AS arena_paths,false AS normal_paths
   FROM public.world_one_trio_ready
   UNION ALL
   SELECT t.slot,t.username,t.actor,t.name,t.starter,c.class_id,2,true,true,true,true,true
   FROM public.world_one_starters t JOIN public.player_accounts a USING(username)
   JOIN public.interlude_characters c ON c.object_id=t.actor AND c.owner_name=t.username AND c.name=t.name
   WHERE a.disabled AND a.password_hash='!disabled-world-one-starter!' AND c.slot=0
    AND t.username='w1_starter_'||t.slot
    AND t.starter=(ARRAY[0,10,18,31,44,53,25,38,49])[1+(t.slot-4)%9]
    -- Only the initial class and its CT0 first/second professions.
    AND (t.starter,c.class_id) IN (
     (0,0),(0,1),(0,4),(0,7),(0,2),(0,3),(0,5),(0,6),(0,8),(0,9),
     (10,10),(10,11),(10,15),(10,12),(10,13),(10,14),(10,16),(10,17),
     (18,18),(18,19),(18,22),(18,20),(18,21),(18,23),(18,24),
     (25,25),(25,26),(25,29),(25,27),(25,28),(25,30),
     (31,31),(31,32),(31,35),(31,33),(31,34),(31,36),(31,37),
     (38,38),(38,39),(38,42),(38,40),(38,41),(38,43),
     (44,44),(44,45),(44,47),(44,46),(44,48),
     (49,49),(49,50),(49,51),(49,52),
     (53,53),(53,54),(53,56),(53,55),(53,57))
    AND NOT EXISTS(SELECT FROM public.interlude_classes b WHERE b.character_id=t.actor AND b.active AND b.slot<>0)
    AND NOT EXISTS(SELECT FROM public.interlude_characters x WHERE x.owner_name=t.username AND x.object_id<>t.actor)
    AND NOT EXISTS(SELECT FROM public.player_sessions x WHERE x.username=t.username)
    AND NOT EXISTS(SELECT FROM public.player_identities x WHERE x.username=t.username)
    AND NOT EXISTS(SELECT FROM public.interlude_gm_events x WHERE x.character_id=t.actor AND x.enabled);
 END IF;
END $install$;
-- No caller-supplied player identifiers, coordinates, names or passwords.
CREATE FUNCTION public.ensure_world_one_starters(first_slot integer,last_slot integer) RETURNS void
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 i integer; a integer; u text; n text; loc record;
 nine boolean := EXISTS(SELECT FROM pg_catalog.pg_attribute
  WHERE attrelid='public.world_one_population_ready'::regclass AND attname='normal_paths' AND NOT attisdropped);
BEGIN
 IF first_slot IS NULL OR last_slot IS NULL OR first_slot<4 OR last_slot>3000
 OR last_slot-first_slot NOT BETWEEN 0 AND 17 OR NOT EXISTS(
 SELECT FROM public.bot_profile WHERE server_id=1 AND settings->>'BotPopulation.enabled'='true'
 AND (settings->>'BotPopulation.maxPlayingPopulation')::integer>=last_slot)
 THEN RAISE EXCEPTION 'Invalid starter allocation'; END IF;
 FOR i IN first_slot..last_slot LOOP
  IF EXISTS(SELECT FROM public.world_one_starters WHERE slot=i) THEN CONTINUE; END IF;
  -- Legacy fills five starting areas first. The opt-in cycle starts at slot 4.
  SELECT * INTO STRICT loc FROM (VALUES
   (0,0,-71338,258271,-3104),(1,10,-90875,248162,-3570),
   (2,18,46045,41251,-3440),(3,31,28295,11063,-4224),
   (4,44,-56733,-113459,-690),(5,53,108644,-173947,-400),
   (6,25,46045,41251,-3440),(7,38,28295,11063,-4224),(8,49,-56733,-113459,-690)
  ) AS z(zone,class_id,x,y,z)
  WHERE zone=CASE WHEN nine THEN (i-4)%9 WHEN i<=18 THEN 1+(i-4)%5 ELSE (i-19)%6 END;
  u:='w1_starter_'||i;
  n:=(ARRAY['Ari','Bryn','Cala','Dori','Eli','Fara','Garo','Hali','Ira','Jori','Kora','Lio'])[1+i%12]
    ||(ARRAY['Moon','Leaf','Dawn','Mist','Star','Snow','Rain','Ash','Hill','Glen'])[1+(i/12)%10]||(1+i/120);
  INSERT INTO public.player_accounts(username,password_hash,disabled) VALUES(u,'!disabled-world-one-starter!',true);
  INSERT INTO public.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
   VALUES(u,0,n,loc.class_id,(i/3)%2,i%4,(i/4)%4,i%3,loc.x,loc.y,loc.z) RETURNING object_id INTO a;
  INSERT INTO public.world_one_starters VALUES(i,u,a,n,loc.class_id);
 END LOOP;
END $$;
REVOKE ALL ON public.world_one_starters,public.world_one_population_ready FROM PUBLIC,l2solo_game,l2solo_web;
REVOKE ALL ON FUNCTION public.ensure_world_one_starters(integer,integer) FROM PUBLIC,l2solo_web;
GRANT EXECUTE ON FUNCTION public.ensure_world_one_starters(integer,integer) TO l2solo_game;
GRANT SELECT ON public.world_one_population_ready TO l2solo_game;
COMMIT;
