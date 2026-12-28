-- +goose Up
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_characters
    DROP CONSTRAINT interlude_characters_class_id_check,
    ADD CONSTRAINT interlude_characters_class_id_check
        CHECK (class_id IN (0,1,4,5,7,10,11,15,18,19,22,25,26,29,31,32,35,38,39,42,44,45,47,49,50,53,54));

ALTER TABLE interlude_quests ADD COLUMN path_counter integer NOT NULL DEFAULT 0
    CHECK (path_counter BETWEEN 0 AND 60);

-- +goose Down
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_characters
    DROP CONSTRAINT interlude_characters_class_id_check,
    ADD CONSTRAINT interlude_characters_class_id_check
        CHECK (class_id IN (0,1,4,5,7,10,11,15,18,19,22,25,26,29,31,32,35,38,39,42,44,45,47,49,53));

LOCK TABLE interlude_quests IN ACCESS EXCLUSIVE MODE;
-- Never silently discard a player's progress on rollback.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM interlude_quests WHERE quest_id IN (416,417) AND stage > 0) THEN
        RAISE EXCEPTION 'active shaman or scavenger quest' USING ERRCODE = '23514';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE interlude_quests DROP COLUMN path_counter;
