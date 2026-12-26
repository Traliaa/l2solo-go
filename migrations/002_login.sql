-- +goose Up
CREATE TABLE player_accounts (
    username text PRIMARY KEY CHECK (username COLLATE "C" ~ '^[a-z0-9_]{3,32}$'),
    password_hash text NOT NULL,
    disabled boolean NOT NULL DEFAULT false,
    window_start timestamptz NOT NULL DEFAULT now(),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5)
);
CREATE TABLE game_servers (
    id integer PRIMARY KEY CHECK (id > 0),
    name text NOT NULL UNIQUE CHECK (length(btrim(name)) BETWEEN 1 AND 64),
    address inet NOT NULL CHECK (family(address) = 4 AND masklen(address) = 32),
    port integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
    online boolean NOT NULL DEFAULT false
);
CREATE TABLE player_sessions (
    username text PRIMARY KEY REFERENCES player_accounts ON DELETE CASCADE,
    digest bytea NOT NULL UNIQUE CHECK (octet_length(digest)=32),
    expires_at timestamptz NOT NULL,
    server_id integer REFERENCES game_servers ON DELETE CASCADE
);
CREATE INDEX player_sessions_server_idx ON player_sessions(server_id);

-- +goose Down
DROP TABLE player_sessions, game_servers, player_accounts;
