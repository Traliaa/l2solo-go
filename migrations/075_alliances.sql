-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.interlude_alliances (
 leader integer PRIMARY KEY REFERENCES public.interlude_clans(leader),
 name text NOT NULL CHECK(name ~ '^[A-Za-z0-9]{2,16}$')
);
CREATE UNIQUE INDEX interlude_alliance_name ON public.interlude_alliances(lower(name));
CREATE INDEX interlude_clans_ally ON public.interlude_clans(alliance) WHERE alliance<>0;
-- +goose StatementBegin
DO $$
DECLARE ns text; role_name text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF ns<>'public' THEN
   -- 071, 072 and 074 only altered the default world. Bring older instances
   -- to the same nullable vitals format, without overwriting existing values.
   EXECUTE format('ALTER TABLE %I.interlude_characters
    ADD COLUMN IF NOT EXISTS qa_dion_leg smallint NOT NULL DEFAULT 0 CHECK(qa_dion_leg BETWEEN -1 AND 1),
    ADD COLUMN IF NOT EXISTS qa_dion_until_ms bigint NOT NULL DEFAULT 0 CHECK(qa_dion_until_ms>=0),
    ADD COLUMN IF NOT EXISTS current_mp double precision CHECK(current_mp BETWEEN 0 AND 2147483647),
    ADD COLUMN IF NOT EXISTS current_hp double precision CHECK(current_hp BETWEEN 0 AND 2147483647),
    ADD COLUMN IF NOT EXISTS current_cp double precision CHECK(current_cp BETWEEN 0 AND 2147483647)',ns);
   -- 069 creates missing clan tables; an older 050-only world can lack alliance.
   IF NOT EXISTS (SELECT FROM pg_attribute WHERE attrelid=to_regclass(format('%I.interlude_clans',ns))
     AND attname='alliance' AND NOT attisdropped) THEN
    EXECUTE format('ALTER TABLE %I.interlude_clans ADD COLUMN alliance integer NOT NULL DEFAULT 0 CHECK(alliance>=0)',ns);
   END IF;
   EXECUTE format('CREATE TABLE %1$I.interlude_alliances (LIKE public.interlude_alliances INCLUDING ALL,
     FOREIGN KEY(leader) REFERENCES %1$I.interlude_clans(leader))',ns);
   EXECUTE format('CREATE INDEX interlude_clans_ally ON %I.interlude_clans(alliance) WHERE alliance<>0',ns);
  END IF;
  FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
   -- Existing column-level grants do not cover the vitals added in 071–072.
   EXECUTE format('GRANT UPDATE(current_hp,current_mp,current_cp,qa_dion_leg,qa_dion_until_ms) ON %I.interlude_characters TO %I',ns,role_name);
   EXECUTE format('GRANT SELECT,INSERT ON %I.interlude_alliances TO %I',ns,role_name);
  END LOOP;
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
-- +goose StatementBegin
DO $$
DECLARE ns text; used boolean;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF to_regclass(format('%I.interlude_alliances',ns)) IS NULL THEN CONTINUE; END IF;
  EXECUTE format('LOCK TABLE %I.interlude_alliances IN ACCESS EXCLUSIVE MODE',ns);
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_alliances)',ns) INTO used;
  IF used THEN RAISE EXCEPTION 'Archive alliances before downgrade'; END IF;
  EXECUTE format('DROP TABLE %I.interlude_alliances',ns);
  EXECUTE format('DROP INDEX IF EXISTS %I.interlude_clans_ally',ns);
 END LOOP;
END $$;
-- +goose StatementEnd
