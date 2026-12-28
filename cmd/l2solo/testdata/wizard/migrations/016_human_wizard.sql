-- +goose Up
-- PostgreSQL validates existing rows under the same lock as the replacement.
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_characters
    DROP CONSTRAINT interlude_characters_class_id_check,
    ADD CONSTRAINT interlude_characters_class_id_check
        CHECK (class_id IN (0,10,11,18,25,31,38,44,49,53));

-- +goose Down
-- Reject the entire rollback if any Wizard remains. Never rewrite a character.
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_characters
    DROP CONSTRAINT interlude_characters_class_id_check,
    ADD CONSTRAINT interlude_characters_class_id_check
        CHECK (class_id IN (0,10,18,25,31,38,44,49,53));
