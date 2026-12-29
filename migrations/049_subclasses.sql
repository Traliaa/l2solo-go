-- +goose Up
-- Active progress remains authoritative in characters and training.
CREATE TABLE interlude_classes (
 character_id integer NOT NULL REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 slot integer NOT NULL CHECK (slot BETWEEN 0 AND 3),
 active boolean NOT NULL,
 class_id integer NOT NULL CHECK (class_id > 0),
 xp bigint NOT NULL CHECK (xp >= 0),
 sp integer NOT NULL CHECK (sp >= 0),
 training jsonb NOT NULL CHECK (jsonb_typeof(training)='array'),
 PRIMARY KEY(character_id,slot)
);
CREATE UNIQUE INDEX interlude_one_active ON interlude_classes(character_id) WHERE active;
-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE interlude_classes IN ACCESS EXCLUSIVE MODE;
 IF EXISTS (SELECT FROM interlude_classes) OR EXISTS (SELECT FROM interlude_quests WHERE quest_id IN (234,235,241,242,246,247,348,373) AND stage<>0) THEN
 RAISE EXCEPTION 'Archive and migrate class and quest progress before rollback';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE interlude_classes;
