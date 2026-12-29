-- +goose Up
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_characters ADD COLUMN pk_kills integer NOT NULL DEFAULT 0 CHECK (pk_kills >= 0);
CREATE TABLE interlude_sin_eaters (
    control_id integer PRIMARY KEY REFERENCES interlude_items(object_id) ON DELETE CASCADE,
    initial_level integer NOT NULL CHECK (initial_level BETWEEN 1 AND 79),
    xp bigint NOT NULL CHECK (xp >= 0),
    sp bigint NOT NULL DEFAULT 0 CHECK (sp >= 0)
);

-- +goose Down
SET LOCAL lock_timeout = '3s';
LOCK TABLE interlude_characters, interlude_quests, interlude_sin_eaters IN ACCESS EXCLUSIVE MODE;
-- Do not erase active penance or a non-zero PK counter.
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT FROM interlude_characters WHERE pk_kills > 0)
    OR EXISTS (SELECT FROM interlude_quests WHERE quest_id=422 AND stage>0)
    OR EXISTS (SELECT FROM interlude_sin_eaters) THEN
    RAISE EXCEPTION 'restore PK, pets and quest state together';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE interlude_sin_eaters;
ALTER TABLE interlude_characters DROP COLUMN pk_kills;
