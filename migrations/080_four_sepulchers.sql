-- +goose Up
SET LOCAL lock_timeout='3s';
-- At most four rows per world. Character IDs are local to server_id.
CREATE TABLE public.four_sepulchers (
 server_id integer NOT NULL REFERENCES public.game_servers(id) ON DELETE CASCADE,
 manager integer NOT NULL CHECK (manager BETWEEN 31921 AND 31924),
 expires_ms bigint NOT NULL CHECK (expires_ms > 0),
 revision integer NOT NULL DEFAULT 0 CHECK (revision >= 0),
 visit jsonb NOT NULL CHECK (jsonb_typeof(visit->'Members') = 'array' AND visit ? 'Members'),
 PRIMARY KEY(server_id,manager)
);
-- +goose StatementBegin
DO $$
DECLARE role_name text;
BEGIN
 FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
  EXECUTE format('GRANT SELECT,INSERT,UPDATE ON public.four_sepulchers TO %I',role_name);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
LOCK TABLE public.four_sepulchers IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT FROM public.four_sepulchers WHERE expires_ms > extract(epoch FROM clock_timestamp())*1000) THEN
  RAISE EXCEPTION 'Four Sepulchers visit still active';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.four_sepulchers;
