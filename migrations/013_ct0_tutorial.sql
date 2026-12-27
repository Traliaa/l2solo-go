-- +goose Up
-- 1 helper, 2 first kill, 3 recommendation, 4 grand master.
CREATE TABLE interlude_tutorial (
    character_id integer PRIMARY KEY REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
    stage integer NOT NULL CHECK (stage BETWEEN 1 AND 4),
    guide_reward boolean NOT NULL DEFAULT false,
    CHECK (NOT guide_reward OR stage >= 3)
);

-- +goose Down
-- Restore tutorial progress from backup before re-enabling it.
DROP TABLE interlude_tutorial;
