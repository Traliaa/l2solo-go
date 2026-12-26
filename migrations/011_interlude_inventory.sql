-- +goose Up
-- A separate marker prevents an empty bag being reissued a starter kit.
CREATE TABLE interlude_bags (
    character_id integer PRIMARY KEY REFERENCES interlude_characters(object_id) ON DELETE CASCADE
);
CREATE TABLE interlude_items (
    object_id integer GENERATED ALWAYS AS IDENTITY (START WITH 1073741824) PRIMARY KEY,
    character_id integer NOT NULL REFERENCES interlude_bags(character_id) ON DELETE CASCADE,
    item_id integer NOT NULL CHECK (item_id>0),
    quantity integer NOT NULL CHECK (quantity>0),
    equipped_slot integer NOT NULL DEFAULT -1 CHECK (equipped_slot BETWEEN -1 AND 16)
);
CREATE INDEX interlude_item_owner ON interlude_items(character_id);
CREATE UNIQUE INDEX interlude_equipped_slot ON interlude_items(character_id,equipped_slot) WHERE equipped_slot>=0;

-- +goose Down
DROP TABLE interlude_items;
DROP TABLE interlude_bags;
