-- +goose Up
CREATE TABLE interlude_recipes (
 character_id integer NOT NULL REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 recipe_id integer NOT NULL CHECK (recipe_id > 0),
 PRIMARY KEY(character_id, recipe_id)
);
-- +goose Down
-- Restore recipe scrolls and learned recipes from the same backup before re-enabling.
DROP TABLE interlude_recipes;
