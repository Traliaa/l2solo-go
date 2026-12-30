-- +goose Up
SET LOCAL lock_timeout='3s';
LOCK TABLE public.game_servers IN SHARE ROW EXCLUSIVE MODE;

-- 040 copies defaults verbatim. Rebind nextval to this world's inventory
-- identity even for tables already cloned by provision_server.
-- +goose StatementBegin
CREATE FUNCTION public.configure_world_warehouse(world_id integer) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 ns text := CASE WHEN world_id=1 THEN 'public' ELSE 'world_'||world_id END;
 seq regclass;
 r text;
 tab text;
BEGIN
 seq := pg_get_serial_sequence(format('%I.interlude_items',ns),'object_id')::regclass;
 IF seq IS NULL OR NOT EXISTS (SELECT FROM pg_class WHERE oid=seq AND relnamespace=ns::regnamespace) THEN
  RAISE EXCEPTION 'Missing local item identity in %',ns;
 END IF;
 -- Worlds created before 050 may not have clan ownership tables.
 IF to_regclass(format('%I.interlude_clans',ns)) IS NULL THEN
  EXECUTE format('CREATE TABLE %1$I.interlude_clans (LIKE public.interlude_clans INCLUDING ALL,
    FOREIGN KEY(leader) REFERENCES %1$I.interlude_characters(object_id))',ns);
 END IF;
 IF to_regclass(format('%I.interlude_members',ns)) IS NULL THEN
  EXECUTE format('CREATE TABLE %1$I.interlude_members (LIKE public.interlude_members INCLUDING ALL,
    FOREIGN KEY(member) REFERENCES %1$I.interlude_characters(object_id) ON DELETE CASCADE,
    FOREIGN KEY(clan) REFERENCES %1$I.interlude_clans(leader))',ns);
 END IF;
 -- Row locking requires UPDATE on at least one column. The nullable
 -- marker cannot carry data. 040 clones it on newly created worlds.
 FOREACH tab IN ARRAY ARRAY['interlude_bags','interlude_members'] LOOP
  IF NOT EXISTS (SELECT FROM pg_attribute WHERE attrelid=format('%I.%I',ns,tab)::regclass
                 AND attname='warehouse_lock' AND NOT attisdropped) THEN
   EXECUTE format('ALTER TABLE %I.%I ADD COLUMN warehouse_lock boolean, ADD CHECK (warehouse_lock IS NULL) NOT VALID',ns,tab);
  END IF;
 END LOOP;
 IF to_regclass(format('%I.interlude_warehouse_items',ns)) IS NULL THEN
  EXECUTE format('CREATE TABLE %1$I.interlude_warehouse_items (
    object_id integer PRIMARY KEY,
    character_id integer REFERENCES %1$I.interlude_characters(object_id) ON DELETE CASCADE,
    clan_id integer REFERENCES %1$I.interlude_clans(leader) ON DELETE RESTRICT,
    item_id integer NOT NULL CHECK(item_id>0),
    quantity integer NOT NULL CHECK(quantity>0),
    enchant_level integer NOT NULL DEFAULT 0 CHECK(enchant_level BETWEEN 0 AND 16 AND (enchant_level=0 OR quantity=1)),
    CHECK((character_id IS NULL) <> (clan_id IS NULL)))',ns);
  EXECUTE format('CREATE INDEX warehouse_personal ON %I.interlude_warehouse_items(character_id,object_id) WHERE character_id IS NOT NULL',ns);
  EXECUTE format('CREATE INDEX warehouse_clan ON %I.interlude_warehouse_items(clan_id,object_id) WHERE clan_id IS NOT NULL',ns);
 END IF;
 EXECUTE format('ALTER TABLE %I.interlude_warehouse_items ALTER COLUMN object_id SET DEFAULT nextval(%L::regclass)',ns,seq::text);
 EXECUTE format('REVOKE ALL ON %I.interlude_warehouse_items FROM PUBLIC',ns);
 FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('soloapp','l2solo_web') LOOP
  EXECUTE format('REVOKE ALL ON %I.interlude_warehouse_items FROM %I',ns,r);
 END LOOP;
 FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
  EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I',ns,r);
  EXECUTE format('GRANT USAGE ON SEQUENCE %s TO %I',seq,r);
  -- 040 grants table-wide UPDATE on new worlds. Transfers change only stack size.
  EXECUTE format('REVOKE UPDATE ON %I.interlude_warehouse_items FROM %I',ns,r);
  EXECUTE format('GRANT SELECT,INSERT,UPDATE(quantity),DELETE ON %I.interlude_warehouse_items TO %I',ns,r);
  EXECUTE format('GRANT SELECT,INSERT,UPDATE(quantity),DELETE ON %I.interlude_items TO %I',ns,r);
  EXECUTE format('GRANT SELECT,UPDATE(rank) ON %I.interlude_clans TO %I',ns,r);
  EXECUTE format('GRANT SELECT,UPDATE(warehouse_lock) ON %1$I.interlude_members,%1$I.interlude_bags TO %2$I',ns,r);
 END LOOP;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.configure_world_warehouse(integer) FROM PUBLIC;
SELECT public.configure_world_warehouse(1);
SELECT public.configure_world_warehouse(id) FROM public.game_servers WHERE chronicle='interlude' AND id<>1;

-- +goose StatementBegin
CREATE FUNCTION public.new_world_warehouse() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 PERFORM public.configure_world_warehouse(NEW.id);
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.new_world_warehouse() FROM PUBLIC;
CREATE TRIGGER world_warehouse AFTER INSERT ON public.game_servers
 FOR EACH ROW WHEN (NEW.chronicle='interlude') EXECUTE FUNCTION public.new_world_warehouse();

-- +goose Down
SET LOCAL lock_timeout='3s';
LOCK TABLE public.game_servers IN SHARE ROW EXCLUSIVE MODE;
DROP TRIGGER world_warehouse ON public.game_servers;
DROP FUNCTION public.new_world_warehouse();
DROP FUNCTION public.configure_world_warehouse(integer);
-- Also guard archived schemas whose directory entries have been removed.
-- Leave clan tables and existing role grants intact.
-- +goose StatementBegin
DO $$
DECLARE ns text; occupied boolean;
BEGIN
 FOR ns IN SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
  WHERE c.relname='interlude_warehouse_items' AND c.relkind='r'
   AND (n.nspname='public' OR n.nspname ~ '^world_[0-9]+$')
   AND c.relowner=(SELECT relowner FROM pg_class WHERE oid='public.interlude_warehouse_items'::regclass)
  ORDER BY n.nspname DESC
 LOOP
  EXECUTE format('LOCK TABLE %I.interlude_warehouse_items IN ACCESS EXCLUSIVE MODE',ns);
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_warehouse_items)',ns) INTO occupied;
  IF occupied THEN RAISE EXCEPTION 'Empty warehouse before downgrade: %',ns; END IF;
  EXECUTE format('DROP TABLE %I.interlude_warehouse_items',ns);
  EXECUTE format('ALTER TABLE %I.interlude_members DROP COLUMN warehouse_lock',ns);
  EXECUTE format('ALTER TABLE %I.interlude_bags DROP COLUMN warehouse_lock',ns);
 END LOOP;
END $$;
-- +goose StatementEnd
