-- +goose Up
SET LOCAL lock_timeout='3s';
-- World 1 is the only CT0 character schema in public (migration 040).
CREATE TABLE public.bot_aid_memory (
    world integer NOT NULL CHECK (world=1),
    helper integer NOT NULL REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
    witness integer NOT NULL REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
    trust integer NOT NULL CHECK (trust BETWEEN 3 AND 100),
    aids integer NOT NULL CHECK (aids BETWEEN 1 AND 1000000),
    helped_at timestamptz NOT NULL CHECK (isfinite(helped_at)),
    cast_ns bigint NOT NULL CHECK (cast_ns>0),
    PRIMARY KEY (world,helper,witness),
    CHECK (helper>0 AND witness>0 AND helper<>witness)
);
CREATE INDEX bot_aid_witness ON public.bot_aid_memory(witness);
REVOKE ALL ON public.bot_aid_memory FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE r text;
BEGIN
 FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('soloapp','l2solo_web','sologin','l2solo_game') LOOP
  EXECUTE format('REVOKE ALL ON public.bot_aid_memory FROM %I',r);
  IF r IN ('sologin','l2solo_game') THEN
   EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON public.bot_aid_memory TO %I',r);
  END IF;
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE public.bot_aid_memory IN ACCESS EXCLUSIVE MODE;
 IF EXISTS(SELECT FROM public.bot_aid_memory) THEN RAISE EXCEPTION 'Archive bot aid history before downgrade'; END IF;
 DROP TABLE public.bot_aid_memory;
END $$;
-- +goose StatementEnd
