-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.interlude_ally_penalties (
 clan integer PRIMARY KEY REFERENCES public.interlude_clans(leader) ON DELETE CASCADE,
 kind integer NOT NULL CHECK(kind BETWEEN 1 AND 4),
 expires_at timestamptz NOT NULL
);
-- +goose StatementBegin
DO $$
DECLARE ns text; role_name text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF to_regclass(format('%I.interlude_alliances',ns)) IS NULL THEN CONTINUE; END IF;
  IF ns<>'public' THEN
   EXECUTE format('CREATE TABLE %1$I.interlude_ally_penalties (LIKE public.interlude_ally_penalties INCLUDING ALL,
     FOREIGN KEY(clan) REFERENCES %1$I.interlude_clans(leader) ON DELETE CASCADE)',ns);
  END IF;
  FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
   EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON %I.interlude_ally_penalties TO %I',ns,role_name);
   EXECUTE format('GRANT UPDATE(alliance) ON %I.interlude_clans TO %I',ns,role_name);
   EXECUTE format('GRANT DELETE ON %I.interlude_alliances TO %I',ns,role_name);
  END LOOP;
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
-- +goose StatementBegin
DO $$
DECLARE ns text; used boolean; role_name text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF to_regclass(format('%I.interlude_ally_penalties',ns)) IS NULL THEN CONTINUE; END IF;
  EXECUTE format('LOCK TABLE %I.interlude_ally_penalties IN ACCESS EXCLUSIVE MODE',ns);
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_ally_penalties WHERE expires_at>statement_timestamp())',ns) INTO used;
  IF used THEN RAISE EXCEPTION 'Active alliance penalties prevent downgrade'; END IF;
  FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
   EXECUTE format('REVOKE DELETE ON %I.interlude_alliances FROM %I',ns,role_name);
  END LOOP;
  EXECUTE format('DROP TABLE %I.interlude_ally_penalties',ns);
 END LOOP;
END $$;
-- +goose StatementEnd
