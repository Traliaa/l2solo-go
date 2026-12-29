-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.bot_market_prices (
 event_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 actor integer NOT NULL REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('ask','bid','craft','rate')),
 product integer NOT NULL CHECK(product>0),
 unit_price integer NOT NULL CHECK(unit_price>0),
 quantity integer NOT NULL CHECK(quantity>=0),
 rate integer NOT NULL CHECK(rate BETWEEN 60 AND 150),
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX bot_market_recent ON public.bot_market_prices(actor,kind,product,event_id DESC);
-- +goose StatementBegin
DO $$
DECLARE role_name text;
BEGIN
 FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
  EXECUTE format('GRANT SELECT,INSERT ON public.bot_market_prices TO %I',role_name);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE public.bot_market_prices IN ACCESS EXCLUSIVE MODE;
 IF EXISTS(SELECT FROM public.bot_market_prices) THEN RAISE EXCEPTION 'Archive market history before downgrade'; END IF;
 DROP TABLE public.bot_market_prices;
END $$;
-- +goose StatementEnd
