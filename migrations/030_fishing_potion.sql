-- +goose Up
-- CT0 Player.storeEffect: paused remaining seconds for skill 2274, main class.
CREATE TABLE interlude_fishing_potion (
 character_id integer PRIMARY KEY REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 skill_level integer NOT NULL CHECK (skill_level BETWEEN 1 AND 8),
 remaining_seconds integer NOT NULL CHECK (remaining_seconds BETWEEN 1 AND 3600)
);
-- +goose Down
-- Archive paused effects before removing support for offline characters.
DROP TABLE interlude_fishing_potion;
