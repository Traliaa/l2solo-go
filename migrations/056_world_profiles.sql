-- +goose Up
SET LOCAL lock_timeout='3s';
LOCK TABLE game_servers IN SHARE ROW EXCLUSIVE MODE;
-- Keep the original singleton visible to previous releases and bootstrap tools.
ALTER TABLE bot_profile DROP CONSTRAINT bot_profile_pkey, DROP CONSTRAINT bot_profile_singleton_check,
 ADD COLUMN server_id integer NOT NULL DEFAULT 1;
ALTER TABLE bot_profile ADD PRIMARY KEY(server_id),
 ADD CONSTRAINT profile_identity CHECK (server_id BETWEEN 1 AND 255 AND singleton=(server_id=1));

-- Preserve live rates for existing worlds. Provider credentials belong to Solo only.
INSERT INTO bot_profile(server_id,singleton,settings)
 SELECT g.id,false,jsonb_strip_nulls(jsonb_build_object(
   'General.expRate',p.settings->'General.expRate','General.spRate',p.settings->'General.spRate',
   'General.adenaRate',p.settings->'General.adenaRate','General.dropChanceRate',p.settings->'General.dropChanceRate'))
 FROM game_servers g CROSS JOIN bot_profile p
 WHERE g.id<>1 AND g.chronicle='interlude' AND p.singleton;

-- +goose StatementBegin
CREATE FUNCTION public.create_world_profile() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
 IF NEW.chronicle='interlude' AND NEW.id<>1 THEN
   INSERT INTO public.bot_profile(server_id,singleton) VALUES(NEW.id,false);
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.create_world_profile() FROM PUBLIC;
CREATE TRIGGER create_world_profile AFTER INSERT ON game_servers
 FOR EACH ROW EXECUTE FUNCTION public.create_world_profile();
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regrole('sologin') IS NOT NULL THEN
   GRANT SELECT(server_id) ON public.bot_profile TO sologin;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
DROP TRIGGER create_world_profile ON game_servers;
DROP FUNCTION public.create_world_profile();
LOCK TABLE bot_profile IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT FROM bot_profile WHERE NOT singleton AND revision>1) THEN
   RAISE EXCEPTION 'export and reconcile edited world profiles before rollback';
 END IF;
END $$;
-- +goose StatementEnd
DELETE FROM bot_profile WHERE NOT singleton;
ALTER TABLE bot_profile DROP COLUMN server_id;
ALTER TABLE bot_profile ADD PRIMARY KEY(singleton), ADD CHECK(singleton);
