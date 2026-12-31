-- +goose Up
SET LOCAL lock_timeout='3s';
-- -1 returning to Dion, 1 approaching Trisha, 0 no recorded intent.
ALTER TABLE interlude_characters
 ADD COLUMN qa_dion_leg smallint NOT NULL DEFAULT 0 CHECK (qa_dion_leg BETWEEN -1 AND 1),
 ADD COLUMN qa_dion_until_ms bigint NOT NULL DEFAULT 0 CHECK (qa_dion_until_ms >= 0);

-- +goose Down
SET LOCAL lock_timeout='3s';
ALTER TABLE interlude_characters DROP COLUMN qa_dion_leg, DROP COLUMN qa_dion_until_ms;
