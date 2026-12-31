-- +goose Up
SET LOCAL lock_timeout='3s';
-- NULL is a legacy or first login. Zero is a saved resource value.
ALTER TABLE interlude_characters
 ADD COLUMN current_hp double precision CHECK (current_hp BETWEEN 0 AND 2147483647),
 ADD COLUMN current_cp double precision CHECK (current_cp BETWEEN 0 AND 2147483647);

-- +goose Down
SET LOCAL lock_timeout='3s';
ALTER TABLE interlude_characters DROP COLUMN current_hp, DROP COLUMN current_cp;
