-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.interlude_shadow_weapons (
    object_id integer PRIMARY KEY REFERENCES public.interlude_items(object_id) ON DELETE CASCADE,
    minutes integer NOT NULL CHECK (minutes BETWEEN 1 AND 120),
    tick_ms integer NOT NULL DEFAULT 60000 CHECK (tick_ms BETWEEN 0 AND 60000)
);


-- +goose StatementBegin
DO $$
DECLARE ns text; r text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF ns<>'public' THEN
   EXECUTE format('CREATE TABLE %I.interlude_shadow_weapons (LIKE public.interlude_shadow_weapons INCLUDING ALL, FOREIGN KEY(object_id) REFERENCES %I.interlude_items(object_id) ON DELETE CASCADE)',ns,ns);
  END IF;
  FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
   EXECUTE format('GRANT SELECT,INSERT,UPDATE(minutes,tick_ms) ON %I.interlude_shadow_weapons TO %I',ns,r);
  END LOOP;
 END LOOP;
END $$;
-- +goose StatementEnd

-- Migration 040 clones interlude tables and their local foreign keys.
-- +goose StatementBegin
CREATE FUNCTION public.new_world_shadow_grants() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF to_regrole('l2solo_game') IS NOT NULL THEN
  EXECUTE format('GRANT SELECT,INSERT,UPDATE(minutes,tick_ms) ON %I.interlude_shadow_weapons TO l2solo_game','world_'||NEW.id);
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.new_world_shadow_grants() FROM PUBLIC;
CREATE TRIGGER world_shadow_grants AFTER INSERT ON public.game_servers
 FOR EACH ROW WHEN (NEW.chronicle='interlude' AND NEW.id<>1) EXECUTE FUNCTION public.new_world_shadow_grants();

-- +goose Down
SET LOCAL lock_timeout='3s';
DROP TRIGGER world_shadow_grants ON public.game_servers;
DROP FUNCTION public.new_world_shadow_grants();
-- +goose StatementBegin
DO $$
DECLARE ns text; used boolean;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  EXECUTE format('LOCK TABLE %I.interlude_shadow_weapons IN ACCESS EXCLUSIVE MODE',ns);
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_shadow_weapons)',ns) INTO used;
  IF used THEN RAISE EXCEPTION 'Cannot remove timers for existing shadow weapons'; END IF;
  EXECUTE format('DROP TABLE %I.interlude_shadow_weapons',ns);
 END LOOP;
END $$;
-- +goose StatementEnd
