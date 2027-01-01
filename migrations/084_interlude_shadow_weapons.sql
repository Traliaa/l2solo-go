-- +goose Up
-- Part of the existing per-world item record, including wipe/restore.
SET LOCAL lock_timeout='3s';
ALTER TABLE public.interlude_items
 ADD COLUMN shadow_minutes integer NOT NULL DEFAULT 0 CHECK(shadow_minutes BETWEEN 0 AND 120 AND (shadow_minutes=0 OR quantity=1)),
 ADD COLUMN shadow_tick_ms integer NOT NULL DEFAULT 60000 CHECK(shadow_tick_ms BETWEEN 0 AND 60000);

-- +goose StatementBegin
DO $$
DECLARE ns text; r text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF ns<>'public' THEN
   EXECUTE format('ALTER TABLE %I.interlude_items
    ADD COLUMN shadow_minutes integer NOT NULL DEFAULT 0 CHECK(shadow_minutes BETWEEN 0 AND 120 AND (shadow_minutes=0 OR quantity=1)),
    ADD COLUMN shadow_tick_ms integer NOT NULL DEFAULT 60000 CHECK(shadow_tick_ms BETWEEN 0 AND 60000)',ns);
  END IF;
  FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
   EXECUTE format('GRANT UPDATE(shadow_minutes,shadow_tick_ms) ON %I.interlude_items TO %I',ns,r);
  END LOOP;
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.new_world_shadow_grants() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF to_regrole('l2solo_game') IS NOT NULL THEN
  EXECUTE format('GRANT UPDATE(shadow_minutes,shadow_tick_ms) ON %I.interlude_items TO l2solo_game','world_'||NEW.id);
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
  EXECUTE format('LOCK TABLE %I.interlude_items IN ACCESS EXCLUSIVE MODE',ns);
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_items WHERE shadow_minutes>0)',ns) INTO used;
  IF used THEN RAISE EXCEPTION 'Cannot remove timers for existing shadow weapons'; END IF;
  EXECUTE format('ALTER TABLE %I.interlude_items DROP COLUMN shadow_minutes,DROP COLUMN shadow_tick_ms',ns);
 END LOOP;
END $$;
-- +goose StatementEnd
