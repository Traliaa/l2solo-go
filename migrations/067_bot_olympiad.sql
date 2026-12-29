-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.bot_olympiad (
 fight_day integer NOT NULL CHECK(fight_day BETWEEN 20000101 AND 99991231),
 winner integer NOT NULL REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
 loser integer NOT NULL REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
 winner_class integer NOT NULL CHECK(winner_class BETWEEN 88 AND 118),
 loser_class integer NOT NULL CHECK(loser_class BETWEEN 88 AND 118),
 CHECK (winner<>loser)
);
CREATE UNIQUE INDEX bot_olympiad_pair ON public.bot_olympiad(fight_day,least(winner,loser),greatest(winner,loser));
CREATE INDEX bot_olympiad_month ON public.bot_olympiad((fight_day/100));
-- +goose StatementBegin
DO $$
DECLARE role_name text;
BEGIN
 FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
  EXECUTE format('GRANT SELECT,INSERT ON public.bot_olympiad TO %I',role_name);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE public.bot_olympiad IN ACCESS EXCLUSIVE MODE;
 IF EXISTS(SELECT FROM public.bot_olympiad) THEN RAISE EXCEPTION 'Archive Olympiad results before downgrade'; END IF;
 DROP TABLE public.bot_olympiad;
END $$;
-- +goose StatementEnd
