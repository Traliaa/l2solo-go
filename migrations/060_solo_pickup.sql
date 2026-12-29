-- +goose Up
-- World pools have a fixed search_path. Character and ground IDs can
-- repeat between worlds, and a ground ID can repeat after restart.
CREATE TABLE public.solo_pickups (
 token text PRIMARY KEY,
 world_name name NOT NULL DEFAULT current_schema(),
 owner_name text NOT NULL,
 character_id integer NOT NULL,
 item_id integer NOT NULL CHECK (item_id>0),
 amount integer NOT NULL CHECK (amount>0),
 stack_id integer NOT NULL CHECK (stack_id>=0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 delivered_at timestamptz,
 result jsonb,
 CHECK ((result IS NULL) = (delivered_at IS NULL))
);
CREATE INDEX solo_pending ON public.solo_pickups(world_name,owner_name,created_at,token) WHERE delivered_at IS NULL;
CREATE INDEX solo_completed ON public.solo_pickups(world_name,delivered_at) WHERE delivered_at IS NOT NULL;
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regrole('sologin') IS NOT NULL THEN
  GRANT SELECT, INSERT, UPDATE, DELETE ON public.solo_pickups TO sologin;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
LOCK TABLE public.solo_pickups IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM public.solo_pickups WHERE delivered_at IS NULL) THEN
  RAISE EXCEPTION 'Recover pending solo loot before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.solo_pickups;
