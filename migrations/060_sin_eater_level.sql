-- +goose Up
-- CT0 permits owners at level 80. The quest records the owner's exact level.
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_sin_eaters
    DROP CONSTRAINT interlude_sin_eaters_initial_level_check,
    ADD CONSTRAINT interlude_sin_eaters_initial_level_check CHECK (initial_level BETWEEN 1 AND 80);

-- +goose Down
-- Fail atomically if a level 80 entry exists. Never lower a saved quest level.
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_sin_eaters
    DROP CONSTRAINT interlude_sin_eaters_initial_level_check,
    ADD CONSTRAINT interlude_sin_eaters_initial_level_check CHECK (initial_level BETWEEN 1 AND 79);
