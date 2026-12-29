-- +goose Up
CREATE TABLE public.visible_loot (
 world_name name NOT NULL DEFAULT current_schema(),
 token text NOT NULL,
 item_id integer NOT NULL CHECK(item_id>0),
 amount integer NOT NULL CHECK(amount>0),
 payload jsonb NOT NULL,
 expires_at timestamptz NOT NULL,
 PRIMARY KEY(world_name,token)
);
CREATE INDEX visible_expiry ON public.visible_loot(world_name,expires_at);
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regrole('sologin') IS NOT NULL THEN
  GRANT SELECT, INSERT, DELETE ON public.visible_loot TO sologin;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
LOCK TABLE public.visible_loot IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM public.visible_loot WHERE expires_at>clock_timestamp()) THEN
  RAISE EXCEPTION 'Recover visible loot before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.visible_loot;
