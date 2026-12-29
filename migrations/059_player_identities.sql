-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.player_identities (
 subject text PRIMARY KEY CHECK (length(subject) BETWEEN 1 AND 255),
 username text NOT NULL UNIQUE REFERENCES public.player_accounts(username)
);
-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE public.player_identities IN ACCESS EXCLUSIVE MODE;
 IF EXISTS (SELECT FROM public.player_identities) THEN
  RAISE EXCEPTION 'preserve linked Keycloak profiles before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.player_identities;
