-- +goose Up
ALTER TABLE interlude_characters
 DROP CONSTRAINT interlude_characters_class_id_check,
 ADD CONSTRAINT interlude_characters_class_id_check CHECK (class_id IN (0,4,5,10,18,25,31,38,44,49,53));

-- +goose Down
-- Fails atomically if a promoted character exists. Never downgrade a character.
ALTER TABLE interlude_characters
 DROP CONSTRAINT interlude_characters_class_id_check,
 ADD CONSTRAINT interlude_characters_class_id_check CHECK (class_id IN (0,10,18,25,31,38,44,49,53));
