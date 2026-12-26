-- +goose Up
-- PostgreSQL 17, UTF8. Keep the unique key independent of the cluster locale.
ALTER TABLE interlude_characters DROP CONSTRAINT IF EXISTS interlude_characters_name_check;
ALTER TABLE interlude_characters ADD CONSTRAINT interlude_characters_name_check
    CHECK (name COLLATE pg_c_utf8 ~ '^[[:alnum:]]{1,16}$' AND name COLLATE pg_c_utf8 !~ U&'[\+010000-\+10FFFF]');
DROP INDEX interlude_character_names;
CREATE UNIQUE INDEX interlude_character_names ON interlude_characters (lower(name COLLATE pg_c_utf8));

-- +goose Down
-- Refuse rollback rather than lose or rewrite incompatible names.
ALTER TABLE interlude_characters DROP CONSTRAINT interlude_characters_name_check;
ALTER TABLE interlude_characters ADD CONSTRAINT interlude_characters_name_check
    CHECK (name COLLATE "C" ~ '^[A-Za-z][A-Za-z0-9]{2,15}$');
DROP INDEX interlude_character_names;
CREATE UNIQUE INDEX interlude_character_names ON interlude_characters (lower(name COLLATE "C"));
