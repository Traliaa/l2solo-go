-- +goose Up
-- Also installable on login-only schema 003 before enabling sandbox migrations.
CREATE TABLE IF NOT EXISTS interlude_characters (
    object_id integer GENERATED ALWAYS AS IDENTITY (START WITH 268435456) PRIMARY KEY,
    owner_name text NOT NULL REFERENCES player_accounts(username),
    slot integer NOT NULL CHECK (slot BETWEEN 0 AND 6),
    name text NOT NULL CHECK (name COLLATE "C" ~ '^[A-Za-z][A-Za-z0-9]{2,15}$'),
    class_id integer NOT NULL CHECK (class_id IN (0,10,18,25,31,38,44,49,53)),
    sex integer NOT NULL CHECK (sex IN (0,1)),
    hair integer NOT NULL CHECK (hair BETWEEN 0 AND 4 + 2 * sex),
    color integer NOT NULL CHECK (color BETWEEN 0 AND 3),
    face integer NOT NULL CHECK (face BETWEEN 0 AND 2),
    UNIQUE(owner_name,slot)
);
CREATE UNIQUE INDEX IF NOT EXISTS interlude_character_names ON interlude_characters (lower(name COLLATE "C"));

-- +goose Down
DROP TABLE interlude_characters;
