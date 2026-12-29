-- +goose Up
SET LOCAL lock_timeout='3s';
-- Secondary worlds need the same narrow panel access as the primary.
-- Only roles already trusted to administer GM decisions receive this access.
-- +goose StatementBegin
CREATE FUNCTION public.configure_world_gm(world_id integer, edition text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 ns text := 'world_' || world_id;
 reader text;
BEGIN
 IF world_id=1 AND edition='interlude' THEN RETURN; END IF;
 IF edition='interlude' AND to_regclass(format('%I.interlude_gm_events',ns)) IS NULL THEN
  -- A world provisioned before migration 045 has no audit table.
  EXECUTE format('CREATE TABLE %I.interlude_gm_events (LIKE public.interlude_gm_events INCLUDING ALL)',ns);
  IF to_regrole('sologin') IS NOT NULL THEN
   EXECUTE format('GRANT SELECT(character_id,owner_name,enabled,revision) ON %I.interlude_gm_events TO sologin',ns);
  END IF;
 END IF;
 FOR reader IN SELECT rolname FROM pg_roles WHERE rolname IN ('soloapp','l2solo_web')
   AND has_column_privilege(oid,'public.interlude_gm_events','enabled','INSERT')
 LOOP
  EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I',ns,reader);
  IF edition='interlude' THEN
   EXECUTE format('GRANT SELECT(object_id,owner_name,name) ON %I.interlude_characters TO %I',ns,reader);
   EXECUTE format('GRANT SELECT, INSERT(character_id,owner_name,character_name,revision,enabled,actor) ON %I.interlude_gm_events TO %I',ns,reader);
  ELSE
   EXECUTE format('GRANT SELECT(id,owner_name,name) ON %I.characters TO %I',ns,reader);
  END IF;
 END LOOP;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.configure_world_gm(integer,text) FROM PUBLIC;
-- +goose StatementBegin
CREATE FUNCTION public.configure_new_world_gm() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 PERFORM public.configure_world_gm(NEW.id,NEW.chronicle);
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.configure_new_world_gm() FROM PUBLIC;
-- PostgreSQL orders AFTER INSERT triggers alphabetically, after provision_server.
CREATE TRIGGER world_gm AFTER INSERT ON public.game_servers
FOR EACH ROW EXECUTE FUNCTION public.configure_new_world_gm();
SELECT public.configure_world_gm(id,chronicle) FROM public.game_servers;

-- +goose Down
SET LOCAL lock_timeout='3s';
DROP TRIGGER world_gm ON public.game_servers;
DROP FUNCTION public.configure_new_world_gm();
DROP FUNCTION public.configure_world_gm(integer,text);
-- Preserve world audit rows. Do not remove grants that may predate this migration.
