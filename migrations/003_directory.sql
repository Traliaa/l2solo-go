-- +goose Up
ALTER TABLE player_accounts ADD COLUMN revision bigint NOT NULL DEFAULT 1;
ALTER TABLE player_sessions ADD COLUMN account_revision bigint NOT NULL DEFAULT 1;
CREATE TABLE directory_events (
    event_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor text NOT NULL,
    action text NOT NULL CHECK (action IN ('create','block','unblock','server')),
    target text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE directory_events;
ALTER TABLE player_sessions DROP COLUMN account_revision;
ALTER TABLE player_accounts DROP COLUMN revision;
