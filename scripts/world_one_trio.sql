-- Optional, once per cluster, as the owner after schema 064. Run with
-- psql -X -v ON_ERROR_STOP=1. Never adopt existing accounts or characters.
BEGIN;
SET LOCAL search_path=pg_catalog,public;
SET LOCAL lock_timeout='3s';
CREATE TABLE public.world_one_trio(
 slot smallint PRIMARY KEY CHECK(slot BETWEEN 1 AND 3),
 username text NOT NULL UNIQUE REFERENCES public.player_accounts(username),
 actor integer NOT NULL UNIQUE REFERENCES public.interlude_characters(object_id),
 name text NOT NULL UNIQUE,
 mixed boolean NOT NULL DEFAULT false
);
INSERT INTO public.player_accounts(username,password_hash,disabled)
 SELECT 'world1_trio_'||i,'!disabled-world-one-trio!',true FROM generate_series(1,3) i;
ALTER TABLE public.player_accounts ADD CONSTRAINT world_one_trio_disabled
 CHECK(username NOT IN ('world1_trio_1','world1_trio_2','world1_trio_3')
 OR (disabled AND password_hash='!disabled-world-one-trio!'));
WITH created AS (
 INSERT INTO public.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 SELECT 'world1_trio_'||i,0,n,CASE WHEN i>1 AND current_setting('l2solo.mixed_cedric',true)='on' THEN 10 ELSE 0 END,i%2,i,0,0,x,y,-3104
 FROM (VALUES (1,'AldenVale',-71322,258267),(2,'BrinaVale',-71354,258299),(3,'CorinVale',-71386,258267)) names(i,n,x,y)
 RETURNING object_id,owner_name,name,class_id
)
INSERT INTO public.world_one_trio SELECT right(owner_name,1)::smallint,owner_name,object_id,name,class_id=10 FROM created;
-- The only mutable fields are ordinary character progression and the
-- runtime heartbeat. The game cannot choose or reassign a service identity.
CREATE VIEW public.world_one_trio_ready AS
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
CREATE TABLE public.local_bot_runtime(
 world integer PRIMARY KEY CHECK(world=1), revision bigint NOT NULL, active integer NOT NULL CHECK(active IN (0,3)),
 state text NOT NULL CHECK(state IN ('off','waiting','running')), seen timestamptz NOT NULL
);
INSERT INTO public.local_bot_runtime VALUES(1,0,0,'off','-infinity');
REVOKE ALL ON public.world_one_trio,public.world_one_trio_ready,public.local_bot_runtime FROM PUBLIC,l2solo_game,l2solo_web;
GRANT SELECT ON public.world_one_trio_ready TO l2solo_game;
GRANT SELECT,UPDATE(revision,active,state,seen) ON public.local_bot_runtime TO l2solo_game;
GRANT SELECT ON public.local_bot_runtime TO l2solo_web;
GRANT SELECT(server_id,revision,settings) ON public.bot_profile TO l2solo_game;
COMMIT;
