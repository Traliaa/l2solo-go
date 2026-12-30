-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.bot_errands (
 actor integer PRIMARY KEY REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
 field_x integer NOT NULL, field_y integer NOT NULL, field_z integer NOT NULL,
 vendor integer NOT NULL, shop integer NOT NULL, heading_back boolean NOT NULL
);
-- +goose StatementBegin
DO $$
DECLARE role_name text;
BEGIN
 FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
  EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON public.bot_errands TO %I',role_name);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE public.bot_errands;
