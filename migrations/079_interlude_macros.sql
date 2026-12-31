-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.interlude_macros (
 character_id integer PRIMARY KEY REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
 next_id integer NOT NULL CHECK(next_id>=1000),
 entries jsonb NOT NULL CHECK(jsonb_typeof(entries)='array' AND jsonb_array_length(entries)<=24)
);
-- +goose StatementBegin
DO $$
DECLARE ns text; role_name text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF ns<>'public' THEN
   EXECUTE format('CREATE TABLE %I.interlude_macros (LIKE public.interlude_macros INCLUDING ALL, FOREIGN KEY(character_id) REFERENCES %I.interlude_characters(object_id) ON DELETE CASCADE)',ns,ns);
  END IF;
  EXECUTE format('ALTER TABLE %I.interlude_shortcuts DROP CONSTRAINT interlude_shortcuts_kind_check, ADD CONSTRAINT interlude_shortcuts_kind_check CHECK(kind BETWEEN 1 AND 4)',ns);
  FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
   EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON %I.interlude_macros TO %I',ns,role_name);
  END LOOP;
 END LOOP;
END $$;
-- +goose StatementEnd

-- 040 clones the updated shortcut check and the per-world macro FK.
-- Its blanket grants only include sologin, not the split game role.
-- +goose StatementBegin
CREATE FUNCTION public.new_world_macro_grants() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF to_regrole('l2solo_game') IS NOT NULL THEN
  EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON %1$I.interlude_macros,%1$I.interlude_shortcuts TO l2solo_game','world_'||NEW.id);
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.new_world_macro_grants() FROM PUBLIC;
CREATE TRIGGER world_macro_grants AFTER INSERT ON public.game_servers
 FOR EACH ROW WHEN (NEW.chronicle='interlude' AND NEW.id<>1) EXECUTE FUNCTION public.new_world_macro_grants();

-- +goose Down
SET LOCAL lock_timeout='3s';
DROP TRIGGER world_macro_grants ON public.game_servers;
DROP FUNCTION public.new_world_macro_grants();
-- +goose StatementBegin
DO $$
DECLARE ns text; used boolean;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  EXECUTE format('LOCK TABLE %I.interlude_macros IN ACCESS EXCLUSIVE MODE',ns);
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_macros WHERE entries<>''[]''::jsonb)',ns) INTO used;
  IF used THEN RAISE EXCEPTION 'Archive and clear macros before downgrade'; END IF;
  EXECUTE format('ALTER TABLE %I.interlude_shortcuts DROP CONSTRAINT interlude_shortcuts_kind_check, ADD CONSTRAINT interlude_shortcuts_kind_check CHECK(kind BETWEEN 1 AND 3)',ns);
  EXECUTE format('DROP TABLE %I.interlude_macros',ns);
 END LOOP;
END $$;
-- +goose StatementEnd
