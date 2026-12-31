-- +goose Up
-- Apply after 074_alliances. New worlds clone public.interlude_clans (040).
SET LOCAL lock_timeout='3s';
ALTER TABLE public.interlude_clans
 ADD COLUMN imperium boolean NOT NULL DEFAULT false,
 ADD COLUMN reputation integer NOT NULL DEFAULT 0 CHECK (reputation BETWEEN -100000000 AND 100000000);
-- +goose StatementBegin
DO $$
DECLARE ns text; role_name text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF to_regclass(format('%I.interlude_clans',ns)) IS NOT NULL THEN
   IF ns<>'public' THEN
    EXECUTE format('ALTER TABLE %I.interlude_clans ADD COLUMN imperium boolean NOT NULL DEFAULT false, ADD COLUMN reputation integer NOT NULL DEFAULT 0 CHECK (reputation BETWEEN -100000000 AND 100000000)',ns);
   END IF;
   FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
    EXECUTE format('GRANT UPDATE(imperium) ON %I.interlude_clans TO %I',ns,role_name);
   END LOOP;
  END IF;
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
  IF to_regclass(format('%I.interlude_clans',ns)) IS NOT NULL THEN
   EXECUTE format('LOCK TABLE %I.interlude_clans IN ACCESS EXCLUSIVE MODE',ns);
   EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_clans WHERE imperium OR reputation<>0)',ns) INTO used;
   IF used THEN RAISE EXCEPTION 'Archive clan skills and reputation before downgrade'; END IF;
   EXECUTE format('ALTER TABLE %I.interlude_clans DROP COLUMN imperium, DROP COLUMN reputation',ns);
  END IF;
 END LOOP;
END $$;
-- +goose StatementEnd
