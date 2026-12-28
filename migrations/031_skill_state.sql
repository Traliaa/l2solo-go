-- +goose Up
-- Active main-class effects and skill timestamps. Skill 2274 remains in 030.
CREATE TABLE interlude_skill_state (
 character_id integer PRIMARY KEY REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 skills jsonb NOT NULL CHECK (jsonb_typeof(skills) = 'array')
);
-- +goose Down
-- Archive offline snapshots first. Downgrade loses paused effects and cooldowns.
DROP TABLE interlude_skill_state;
