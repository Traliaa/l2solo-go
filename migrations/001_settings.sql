-- +goose Up
CREATE TABLE settings (
 id boolean PRIMARY KEY DEFAULT true CHECK (id),
 revision bigint NOT NULL DEFAULT 1,
 agents integer NOT NULL DEFAULT 100 CHECK (agents BETWEEN 0 AND 3000),
 paused boolean NOT NULL DEFAULT true
);
INSERT INTO settings DEFAULT VALUES;
CREATE TABLE changes (
 revision bigint PRIMARY KEY,
 agents integer NOT NULL,
 paused boolean NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT now(),
 actor text NOT NULL DEFAULT 'admin'
);
-- +goose Down
DROP TABLE changes, settings;
