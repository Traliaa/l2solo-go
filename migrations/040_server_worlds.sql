-- +goose Up
SET LOCAL lock_timeout = '3s';
ALTER TABLE game_servers ADD COLUMN chronicle text NOT NULL DEFAULT 'interlude'
    CHECK (chronicle IN ('interlude','hf5'));
ALTER TABLE game_servers ADD CONSTRAINT supported_engine CHECK (chronicle <> 'hf5' OR NOT online);

-- Only the migration owner needs CREATE on the database. Never reuse an
-- existing namespace, even if an operator has deleted a directory entry.
-- +goose StatementBegin
CREATE FUNCTION public.create_world(world_id integer, edition text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    ns text := 'world_' || world_id;
    tab text;
    fk record;
    tables text[];
BEGIN
    IF world_id = 1 AND edition = 'interlude' THEN
        RETURN; -- Existing live characters and their original identity sequences.
    END IF;
    EXECUTE format('CREATE SCHEMA %I', ns);
    IF edition = 'hf5' THEN
        -- Keep the future engine independent of CT0 class, appearance and slot checks.
        EXECUTE format('CREATE TABLE %I.characters (
            id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            owner_name text NOT NULL REFERENCES public.player_accounts(username),
            slot integer NOT NULL CHECK (slot >= 0),
            name text NOT NULL CHECK (btrim(name) <> ''''),
            UNIQUE(owner_name,slot))', ns);
        EXECUTE format('CREATE UNIQUE INDEX character_names ON %I.characters(lower(name))', ns);
        EXECUTE format('CREATE TABLE %I.items (
            id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            character_id bigint NOT NULL REFERENCES %I.characters(id) ON DELETE CASCADE,
            item_id integer NOT NULL CHECK (item_id > 0),
            quantity bigint NOT NULL CHECK (quantity > 0))', ns, ns);
        EXECUTE format('CREATE INDEX item_owner ON %I.items(character_id)', ns);
        RETURN;
    END IF;
    -- Only world tables owned by the same trusted role as the character table.
    SELECT array_agg(relname::text ORDER BY relname) INTO tables FROM pg_class
    WHERE relnamespace='public'::regnamespace AND relkind='r'
      AND starts_with(relname, 'interlude_')
      AND relowner=(SELECT relowner FROM pg_class WHERE oid='public.interlude_characters'::regclass);
    FOREACH tab IN ARRAY tables LOOP
        EXECUTE format('CREATE TABLE %I.%I (LIKE public.%I INCLUDING ALL)', ns, tab, tab);
    END LOOP;
    -- LIKE creates independent identity sequences and indexes, but omits FKs.
    FOR fk IN SELECT c.relname, k.conname, pg_get_constraintdef(k.oid) AS def
        FROM pg_constraint k JOIN pg_class c ON c.oid=k.conrelid
        WHERE c.relnamespace='public'::regnamespace AND c.relname=ANY(tables) AND k.contype='f'
    LOOP
        EXECUTE format('ALTER TABLE %I.%I ADD CONSTRAINT %I %s', ns, fk.relname, fk.conname,
            replace(fk.def,'REFERENCES public.interlude_',format('REFERENCES %I.interlude_',ns)));
    END LOOP;
    EXECUTE format('INSERT INTO %I.interlude_fishing_championship VALUES (true, ''{}'')', ns);
    IF to_regrole('sologin') IS NOT NULL THEN
        EXECUTE format('GRANT USAGE ON SCHEMA %I TO sologin', ns);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA %I TO sologin', ns);
    END IF;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.create_world(integer,text) FROM PUBLIC;

-- +goose StatementBegin
CREATE FUNCTION public.provision_server() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF (OLD.id,OLD.chronicle) IS DISTINCT FROM (NEW.id,NEW.chronicle) THEN
            RAISE EXCEPTION 'server identity is immutable';
        END IF;
    ELSE
        PERFORM public.create_world(NEW.id, NEW.chronicle);
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.provision_server() FROM PUBLIC;
CREATE TRIGGER provision_server AFTER INSERT OR UPDATE OF id,chronicle ON game_servers
FOR EACH ROW EXECUTE FUNCTION public.provision_server();
SELECT public.create_world(id,chronicle) FROM game_servers;
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regrole('soloapp') IS NOT NULL THEN
        GRANT INSERT(chronicle) ON public.game_servers TO soloapp;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM game_servers WHERE id <> 1 OR chronicle <> 'interlude') THEN
        RAISE EXCEPTION 'archive additional worlds and remove their directory entries before downgrade';
    END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER provision_server ON game_servers;
DROP FUNCTION public.provision_server();
DROP FUNCTION public.create_world(integer,text);
ALTER TABLE game_servers DROP COLUMN chronicle;
