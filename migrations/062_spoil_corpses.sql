-- +goose Up
CREATE TABLE public.spoil_corpses (
 world_name name NOT NULL DEFAULT current_schema(),
 token text NOT NULL,
 payload jsonb NOT NULL,
 expires_at timestamptz NOT NULL,
 swept boolean NOT NULL DEFAULT false,
 consumed boolean NOT NULL DEFAULT false,
 PRIMARY KEY(world_name,token)
);
CREATE INDEX spoil_expiry ON public.spoil_corpses(world_name,expires_at);
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regrole('sologin') IS NOT NULL THEN
  GRANT SELECT, INSERT, DELETE, UPDATE ON public.spoil_corpses TO sologin;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
LOCK TABLE public.spoil_corpses IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM public.spoil_corpses WHERE expires_at>clock_timestamp()) THEN
  RAISE EXCEPTION 'Wait for active spoil corpses before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.spoil_corpses;
