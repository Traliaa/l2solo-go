-- Run once as owner after world_one_population.sql, before enabling world 2.
BEGIN;
SET LOCAL search_path=pg_catalog,public;
SET LOCAL lock_timeout='3s';
ALTER TABLE public.local_bot_runtime DROP CONSTRAINT local_bot_runtime_world_check,
 ADD CONSTRAINT local_bot_runtime_world_check CHECK(world IN (1,2));
INSERT INTO public.local_bot_runtime VALUES(2,0,0,'off','-infinity');
CREATE TABLE public.world_two_starters(
 slot integer PRIMARY KEY CHECK(slot BETWEEN 1 AND 3000),
 username text UNIQUE NOT NULL REFERENCES public.player_accounts(username),
 actor integer UNIQUE NOT NULL REFERENCES world_2.interlude_characters(object_id),
 name text UNIQUE NOT NULL, starter integer NOT NULL
);
ALTER TABLE public.player_accounts ADD CONSTRAINT world_two_starter_disabled
 CHECK(username !~ '^w2_starter_[0-9]+$' OR (disabled AND password_hash='!disabled-world-two-starter!'));
-- Fail the installation on namespace collisions rather than locking a player out.
CREATE VIEW public.world_two_population_ready AS
 SELECT t.slot,t.username,t.actor,t.name,t.starter
 FROM public.world_two_starters t JOIN public.player_accounts a USING(username)
 JOIN world_2.interlude_characters c ON c.object_id=t.actor AND c.owner_name=t.username AND c.name=t.name
 WHERE a.disabled AND a.password_hash='!disabled-world-two-starter!' AND c.slot=0 AND c.class_id=t.starter
 AND NOT EXISTS(SELECT FROM world_2.interlude_characters x WHERE x.owner_name=t.username AND x.object_id<>t.actor)
 AND NOT EXISTS(SELECT FROM public.player_sessions x WHERE x.username=t.username)
 AND NOT EXISTS(SELECT FROM public.player_identities x WHERE x.username=t.username)
 AND NOT EXISTS(SELECT FROM world_2.interlude_gm_events x WHERE x.character_id=t.actor AND x.enabled);
-- No caller-supplied player identifiers, coordinates, names or passwords.
CREATE FUNCTION public.ensure_world_two_starters(first_slot integer,last_slot integer) RETURNS void
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 i integer; a integer; u text; n text; loc record;
BEGIN
 IF first_slot IS NULL OR last_slot IS NULL OR first_slot<1 OR last_slot>3000
 OR last_slot-first_slot NOT BETWEEN 0 AND 17 OR NOT EXISTS(
 SELECT FROM public.bot_profile WHERE server_id=2 AND settings->>'BotPopulation.enabled'='true'
 AND (settings->>'BotPopulation.maxPlayingPopulation')::integer>=last_slot)
 THEN RAISE EXCEPTION 'Invalid starter allocation'; END IF;
 FOR i IN first_slot..last_slot LOOP
  IF EXISTS(SELECT FROM public.world_two_starters WHERE slot=i) THEN CONTINUE; END IF;
  -- First three waves fill the five other starting areas, then rotate all six.
  SELECT * INTO STRICT loc FROM (VALUES
   (0,0,-71338,258271,-3104),(1,10,-90875,248162,-3570),
   (2,18,46045,41251,-3440),(3,31,28295,11063,-4224),
   (4,44,-56733,-113459,-690),(5,53,108644,-173947,-400)
  ) AS z(zone,class_id,x,y,z)
  WHERE zone=CASE WHEN i<=3 THEN 0 WHEN i<=18 THEN 1+(i-4)%5 ELSE (i-19)%6 END;
  u:='w2_starter_'||i;
  n:=(ARRAY['Ari','Bryn','Cala','Dori','Eli','Fara','Garo','Hali','Ira','Jori','Kora','Lio'])[1+i%12]
    ||(ARRAY['Oak','Bay','Ice','Sky','Sun','Wolf','Fox','Sea','Rock','Dune'])[1+(i/12)%10]||(1+i/120);
  INSERT INTO public.player_accounts(username,password_hash,disabled) VALUES(u,'!disabled-world-two-starter!',true);
  INSERT INTO world_2.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
   VALUES(u,0,n,loc.class_id,(i/3)%2,i%4,(i/4)%4,i%3,loc.x,loc.y,loc.z) RETURNING object_id INTO a;
  INSERT INTO public.world_two_starters VALUES(i,u,a,n,loc.class_id);
 END LOOP;
END $$;
REVOKE ALL ON public.world_two_starters,public.world_two_population_ready FROM PUBLIC,l2solo_game,l2solo_web;
REVOKE ALL ON FUNCTION public.ensure_world_two_starters(integer,integer) FROM PUBLIC,l2solo_web;
GRANT EXECUTE ON FUNCTION public.ensure_world_two_starters(integer,integer) TO l2solo_game;
GRANT SELECT ON public.world_two_population_ready TO l2solo_game;
-- Explicitly replace the old sandbox target before allowing any admission.
DO $$
BEGIN
 UPDATE public.bot_profile SET revision=revision+1,actor='world_two_population',changed_at=now(),
 settings=settings || '{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"18"}'::jsonb
 WHERE server_id=2 AND EXISTS(SELECT FROM public.game_servers WHERE id=2 AND chronicle='interlude');
 IF NOT FOUND THEN RAISE EXCEPTION 'Missing world 2 profile'; END IF;
END $$;
SELECT public.ensure_world_two_starters(1,18);
COMMIT;
