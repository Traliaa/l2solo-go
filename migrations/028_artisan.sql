-- +goose Up
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_characters
    DROP CONSTRAINT interlude_characters_class_id_check,
    ADD CONSTRAINT interlude_characters_class_id_check
        CHECK (class_id IN (0,1,4,5,7,10,11,15,18,19,22,25,26,29,31,32,35,38,39,42,44,45,47,49,50,53,54,56));

-- +goose Down
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_characters
    DROP CONSTRAINT interlude_characters_class_id_check,
    ADD CONSTRAINT interlude_characters_class_id_check
        CHECK (class_id IN (0,1,4,5,7,10,11,15,18,19,22,25,26,29,31,32,35,38,39,42,44,45,47,49,50,53,54));
