-- +goose Up
SET LOCAL lock_timeout='3s';
-- NULL distinguishes first login and pre-migration characters from exhausted MP.
ALTER TABLE interlude_characters ADD COLUMN current_mp double precision
 CHECK (current_mp >= 0 AND current_mp <= 2147483647);

-- +goose Down
SET LOCAL lock_timeout='3s';
ALTER TABLE interlude_characters DROP COLUMN current_mp;
