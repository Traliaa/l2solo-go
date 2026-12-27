-- +goose Up
CREATE TABLE interlude_training (
 character_id integer NOT NULL REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 skill_id integer NOT NULL CHECK (skill_id > 0),
 skill_level integer NOT NULL CHECK (skill_level > 0),
 PRIMARY KEY(character_id,skill_id)
);
-- +goose Down
-- Restore training and spent SP/items together before enabling training again.
DROP TABLE interlude_training;
