-- +goose Up
CREATE TABLE interlude_shadow_weapons (
    object_id integer PRIMARY KEY REFERENCES interlude_items(object_id) ON DELETE CASCADE,
    minutes integer NOT NULL CHECK (minutes BETWEEN 1 AND 120),
    tick_ms integer NOT NULL DEFAULT 60000 CHECK (tick_ms BETWEEN 0 AND 60000)
);

-- +goose Down
DROP TABLE interlude_shadow_weapons;
