-- Explicit operator action. No runtime provisioning privileges.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='3s';
SET LOCAL statement_timeout='15s';
SELECT set_config('l2solo.qa_mode', :'mode', true);
DO $$
DECLARE
 action text := current_setting('l2solo.qa_mode');
 fresh boolean;
 registered integer;
 bound integer;
 r record;
 created_actor_id integer;
BEGIN
 IF action NOT IN ('create','restore') OR NOT EXISTS (SELECT FROM public.game_servers AS gs WHERE gs.id=1)
    OR NOT pg_try_advisory_xact_lock(127837,1) THEN
   RAISE EXCEPTION 'Invalid QA mode, missing world 1 or active pilot';
 END IF;
 fresh := to_regclass('public.world_one_qa') IS NULL;
 IF fresh THEN
   IF action <> 'create' THEN RAISE EXCEPTION 'Missing QA registry'; END IF;
   CREATE TABLE public.world_one_qa (
     slot integer PRIMARY KEY CHECK(slot BETWEEN 1 AND 5),
     username text UNIQUE NOT NULL REFERENCES public.player_accounts(username),
     actor integer UNIQUE REFERENCES public.interlude_characters(object_id) ON DELETE SET NULL,
     name text UNIQUE NOT NULL, starter integer NOT NULL
   );
   ALTER TABLE public.player_accounts ADD CONSTRAINT world_one_qa_disabled CHECK (
     username NOT IN ('qa_human_1','qa_elf_1','qa_darkelf_1','qa_orc_1','qa_dwarf_1')
     OR (disabled AND password_hash='!qa-world-one-v1!'||username));
 END IF;
 LOCK TABLE public.world_one_qa IN EXCLUSIVE MODE;
 SELECT count(*),count(actor) INTO registered,bound FROM public.world_one_qa;
 IF NOT fresh AND (registered<>5 OR bound<>CASE WHEN action='restore' THEN 0 ELSE 5 END)
 THEN RAISE EXCEPTION 'Unexpected registry state for %',action; END IF;
 FOR r IN SELECT * FROM (VALUES
   (1,'qa_human_1','QAHuman1',0,-71338,258271,-3104),
   (2,'qa_elf_1','QAElf1',18,46045,41251,-3440),
   (3,'qa_darkelf_1','QADarkElf1',31,28295,11063,-4224),
   (4,'qa_orc_1','QAOrc1',44,-56733,-113459,-690),
   (5,'qa_dwarf_1','QADwarf1',53,108644,-173947,-400)
 ) AS roster(slot,login,nick,starter,x,y,z) LOOP
   IF fresh THEN
     -- Unique keys reject even an existing account with an identical marker.
     INSERT INTO public.player_accounts(username,password_hash,disabled)
       VALUES(r.login,'!qa-world-one-v1!'||r.login,true);
     INSERT INTO public.world_one_qa(slot,username,name,starter)
       VALUES(r.slot,r.login,r.nick,r.starter);
   ELSIF NOT EXISTS (
     SELECT FROM public.world_one_qa q JOIN public.player_accounts a USING(username)
     WHERE q.slot=r.slot AND q.username=r.login AND q.name=r.nick AND q.starter=r.starter
       AND a.disabled AND a.password_hash='!qa-world-one-v1!'||a.username
   ) THEN RAISE EXCEPTION 'Untrusted QA slot %',r.slot;
   END IF;
   IF fresh OR action='restore' THEN
     INSERT INTO public.interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
       VALUES(r.login,0,r.nick,r.starter,0,0,0,0,r.x,r.y,r.z) RETURNING object_id INTO created_actor_id;
     UPDATE public.world_one_qa AS qa SET actor=created_actor_id WHERE qa.slot=r.slot;
   END IF;
 END LOOP;
END $$;
CREATE OR REPLACE VIEW public.world_one_qa_ready AS
 SELECT q.slot,q.username,q.actor,q.name,q.starter,c.class_id,c.xp
 FROM public.world_one_qa q JOIN public.player_accounts a USING(username)
 JOIN public.interlude_characters c ON c.object_id=q.actor AND c.owner_name=q.username AND c.name=q.name
 WHERE a.disabled AND a.password_hash='!qa-world-one-v1!'||a.username AND c.slot=0
 AND NOT EXISTS(SELECT FROM public.interlude_characters x WHERE x.owner_name=q.username AND x.object_id<>q.actor)
 AND NOT EXISTS(SELECT FROM public.player_sessions x WHERE x.username=q.username)
 AND NOT EXISTS(SELECT FROM public.player_identities x WHERE x.username=q.username)
 AND NOT EXISTS(SELECT FROM public.interlude_gm_events x WHERE x.character_id=q.actor AND x.enabled);
REVOKE ALL ON public.world_one_qa,public.world_one_qa_ready FROM PUBLIC,l2solo_game,l2solo_web;
GRANT SELECT ON public.world_one_qa_ready TO l2solo_game;
DO $$
BEGIN
 IF (SELECT count(*) FROM public.world_one_qa_ready)<>5 THEN
   RAISE EXCEPTION 'QA roster incomplete or unsafe';
 END IF;
END $$;
SELECT * FROM public.world_one_qa_ready ORDER BY slot;
COMMIT;
