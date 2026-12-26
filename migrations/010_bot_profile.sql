-- +goose Up
CREATE TABLE bot_profile (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    revision bigint NOT NULL DEFAULT 1,
    settings jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(settings)='object'),
    credential bytea NOT NULL DEFAULT ''::bytea,
    actor text NOT NULL DEFAULT 'bootstrap',
    changed_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO bot_profile DEFAULT VALUES;
-- +goose Down
DROP TABLE bot_profile;
