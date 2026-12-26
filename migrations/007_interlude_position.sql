-- +goose Up
-- Existing characters start at the original village spawn. Bounds cover the Talking Island region.
ALTER TABLE interlude_characters
    ADD COLUMN IF NOT EXISTS pos_x integer NOT NULL DEFAULT -84141 CHECK (pos_x BETWEEN -98304 AND -65537),
    ADD COLUMN IF NOT EXISTS pos_y integer NOT NULL DEFAULT 244623 CHECK (pos_y BETWEEN 229376 AND 262143),
    ADD COLUMN IF NOT EXISTS pos_z integer NOT NULL DEFAULT -3729 CHECK (pos_z BETWEEN -32768 AND 32767),
    ADD COLUMN IF NOT EXISTS heading integer NOT NULL DEFAULT 0 CHECK (heading BETWEEN 0 AND 65535);

-- +goose Down
ALTER TABLE interlude_characters DROP COLUMN heading, DROP COLUMN pos_z, DROP COLUMN pos_y, DROP COLUMN pos_x;
