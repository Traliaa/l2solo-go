-- +goose Up
SET LOCAL lock_timeout='3s';
LOCK TABLE public.game_servers IN SHARE ROW EXCLUSIVE MODE;
-- Only actual academy members have a row. A regular clan invitation never
-- creates one. Removing either participant invalidates the relationship.
-- +goose StatementBegin
DO $$
DECLARE ns text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  -- Worlds created by 040 before 049/050/063 lack the clan and quest
  -- prerequisites. LIKE copies current checks and indexes, but not FKs.
  IF ns<>'public' THEN
   IF to_regclass(format('%I.interlude_classes',ns)) IS NULL THEN
    EXECUTE format('CREATE TABLE %I.interlude_classes (
     LIKE public.interlude_classes INCLUDING ALL,
     FOREIGN KEY(character_id) REFERENCES %I.interlude_characters(object_id) ON DELETE CASCADE)',ns,ns);
   END IF;
   IF to_regclass(format('%I.interlude_clans',ns)) IS NULL THEN
    EXECUTE format('CREATE TABLE %I.interlude_clans (
     LIKE public.interlude_clans INCLUDING ALL,
     FOREIGN KEY(leader) REFERENCES %I.interlude_characters(object_id))',ns,ns);
   ELSIF NOT EXISTS (SELECT FROM pg_catalog.pg_attribute
      WHERE attrelid=to_regclass(format('%I.interlude_clans',ns)) AND attname='alliance' AND NOT attisdropped) THEN
    -- A world provisioned between 050 and 051 has the three-column clan row.
    EXECUTE format('ALTER TABLE %I.interlude_clans ADD COLUMN alliance integer NOT NULL DEFAULT 0 CHECK(alliance>=0)',ns);
   END IF;
   IF to_regclass(format('%I.interlude_members',ns)) IS NULL THEN
    EXECUTE format('CREATE TABLE %I.interlude_members (
     LIKE public.interlude_members INCLUDING ALL,
     FOREIGN KEY(member) REFERENCES %I.interlude_characters(object_id) ON DELETE CASCADE,
     FOREIGN KEY(clan) REFERENCES %I.interlude_clans(leader))',ns,ns,ns);
   END IF;
   IF to_regclass(format('%I.interlude_profession_vars',ns)) IS NULL THEN
    EXECUTE format('CREATE TABLE %I.interlude_profession_vars (
     LIKE public.interlude_profession_vars INCLUDING ALL,
     FOREIGN KEY(character_id,quest_id) REFERENCES %I.interlude_quests(character_id,quest_id) ON DELETE CASCADE)',ns,ns);
   END IF;
  END IF;
  EXECUTE format('CREATE TABLE %I.interlude_academies (
   clan integer PRIMARY KEY REFERENCES %I.interlude_clans(leader) ON DELETE CASCADE,
   name text NOT NULL CHECK(name COLLATE "C" ~ ''^[A-Za-z0-9]{2,16}$''))',ns,ns);
  EXECUTE format('CREATE UNIQUE INDEX academy_name ON %I.interlude_academies(lower(name))',ns);
  EXECUTE format('CREATE TABLE %I.interlude_academy (
   apprentice integer PRIMARY KEY REFERENCES %I.interlude_members(member) ON DELETE CASCADE,
   sponsor integer UNIQUE REFERENCES %I.interlude_members(member) ON DELETE SET NULL,
   CHECK(apprentice<>sponsor))',ns,ns,ns);
 END LOOP;
END $$;
-- +goose StatementEnd

-- 040 clones interlude_* and their foreign keys but grants broad DML to
-- sologin and does not configure l2solo_game. Apply the same academy ACL
-- after provisioning as for existing worlds.
-- +goose StatementBegin
CREATE FUNCTION public.academy_grants(world_id integer) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE ns text := CASE WHEN world_id=1 THEN 'public' ELSE 'world_'||world_id END;
 role_name text;
BEGIN
 FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
  EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I',ns,role_name);
  IF world_id<>1 THEN
   EXECUTE format('GRANT SELECT,INSERT,UPDATE(rank) ON %I.interlude_clans TO %I',ns,role_name);
   EXECUTE format('GRANT SELECT,INSERT,DELETE ON %I.interlude_members TO %I',ns,role_name);
   EXECUTE format('GRANT SELECT,INSERT,UPDATE(data) ON %I.interlude_profession_vars TO %I',ns,role_name);
   EXECUTE format('GRANT SELECT,INSERT,UPDATE ON %I.interlude_classes TO %I',ns,role_name);
  END IF;
  EXECUTE format('REVOKE ALL ON %I.interlude_academies,%I.interlude_academy FROM %I',ns,ns,role_name);
  EXECUTE format('GRANT SELECT,INSERT ON %I.interlude_academies TO %I',ns,role_name);
  EXECUTE format('GRANT SELECT,INSERT(apprentice),UPDATE(sponsor) ON %I.interlude_academy TO %I',ns,role_name);
 END LOOP;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.academy_grants(integer) FROM PUBLIC;
SELECT public.academy_grants(id) FROM (
 SELECT 1 AS id UNION SELECT id FROM public.game_servers WHERE chronicle='interlude' AND id<>1
) worlds;

-- +goose StatementBegin
CREATE FUNCTION public.new_world_academy() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF NEW.chronicle='interlude' THEN
  PERFORM public.academy_grants(NEW.id);
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.new_world_academy() FROM PUBLIC;
CREATE TRIGGER world_academy AFTER INSERT ON public.game_servers
 FOR EACH ROW EXECUTE FUNCTION public.new_world_academy();

-- +goose Down
SET LOCAL lock_timeout='3s';
LOCK TABLE public.game_servers IN SHARE ROW EXCLUSIVE MODE;
-- Keep older prerequisites, their data and their grants. A rollback of
-- academy support must not undo clan membership or subclass progress.
DROP TRIGGER world_academy ON public.game_servers;
DROP FUNCTION public.new_world_academy();
DROP FUNCTION public.academy_grants(integer);
-- +goose StatementBegin
DO $$
DECLARE ns text; used boolean;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  EXECUTE format('LOCK TABLE %I.interlude_quests IN SHARE MODE',ns);
  EXECUTE format('LOCK TABLE %I.interlude_academies, %I.interlude_academy IN ACCESS EXCLUSIVE MODE',ns,ns);
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_quests WHERE quest_id IN (118,501,503) AND stage>0)',ns) INTO used;
  IF used THEN RAISE EXCEPTION 'Active clan quests in %',ns; END IF;
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_academy) OR EXISTS(SELECT FROM %I.interlude_academies)',ns,ns) INTO used;
  IF used THEN RAISE EXCEPTION 'Archive academy membership before downgrade'; END IF;
  EXECUTE format('DROP TABLE %I.interlude_academy, %I.interlude_academies',ns,ns);
 END LOOP;
END $$;
-- +goose StatementEnd
