-- +goose Up
CREATE TABLE avatars (
    name text PRIMARY KEY CHECK (name COLLATE "C" ~ '^[a-z][a-z0-9_]{2,19}$'),
    owner_name text NOT NULL REFERENCES player_accounts(username),
    slot smallint NOT NULL CHECK (slot BETWEEN 1 AND 4),
    x integer NOT NULL DEFAULT 0 CHECK (x BETWEEN -64 AND 64),
    y integer NOT NULL DEFAULT 0 CHECK (y BETWEEN -64 AND 64),
    UNIQUE(owner_name, slot)
);

ALTER TABLE player_sessions ADD COLUMN avatar text REFERENCES avatars(name);

-- +goose Down
ALTER TABLE player_sessions DROP COLUMN avatar;
DROP TABLE avatars;
