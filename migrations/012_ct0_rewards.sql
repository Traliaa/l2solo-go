-- +goose Up
ALTER TABLE interlude_characters
    ADD COLUMN xp bigint NOT NULL DEFAULT 0 CHECK (xp >= 0),
    ADD COLUMN sp integer NOT NULL DEFAULT 0 CHECK (sp >= 0);
CREATE UNIQUE INDEX interlude_adena ON interlude_items(character_id,item_id) WHERE item_id=57;

-- +goose Down
DROP INDEX interlude_adena;
ALTER TABLE interlude_characters DROP COLUMN xp, DROP COLUMN sp;
