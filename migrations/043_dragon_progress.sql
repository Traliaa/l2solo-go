-- +goose Up
SET LOCAL lock_timeout = '3s';
CREATE TABLE interlude_dragons (
 control_id integer PRIMARY KEY REFERENCES interlude_items(object_id) ON DELETE CASCADE,
 xp bigint NOT NULL CHECK (xp >= 0)
);
-- Keep the original identity even when a flute leaves the inventory.
CREATE TABLE interlude_adventure (
 character_id integer PRIMARY KEY REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 control_id integer NOT NULL CHECK (control_id > 0)
);

-- +goose Down
-- Restore items, quests and pet progress together.
DROP TABLE interlude_adventure;
DROP TABLE interlude_dragons;
