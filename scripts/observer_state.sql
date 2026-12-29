BEGIN;
SET LOCAL lock_timeout='4s';
CREATE SCHEMA IF NOT EXISTS world_observer;
REVOKE ALL ON SCHEMA world_observer FROM PUBLIC;
CREATE OR REPLACE VIEW world_observer.heroes AS
 SELECT c.object_id,c.name,c.class_id,c.xp,c.sp,
 (SELECT count(*) FROM public.interlude_training t WHERE t.character_id=c.object_id) AS skills,
 (SELECT count(*) FROM public.interlude_items i WHERE i.character_id=c.object_id AND i.equipped_slot>=0) AS equipped
 FROM public.interlude_characters c;
GRANT SELECT ON world_observer.heroes TO l2solo_web;
GRANT USAGE ON SCHEMA world_observer TO l2solo_web;
GRANT SELECT(id,name,port,chronicle,reported_at,runtime_state,online) ON public.game_servers TO l2solo_web;
COMMIT;
