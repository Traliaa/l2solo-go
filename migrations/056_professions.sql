-- +goose Up
SET LOCAL lock_timeout = '3s';
-- CT0 classes from the nine starters through third professions. 58..87 are unused.
ALTER TABLE interlude_characters DROP CONSTRAINT interlude_characters_class_id_check,
 ADD CONSTRAINT interlude_characters_class_id_check CHECK
 (class_id BETWEEN 0 AND 57 OR class_id BETWEEN 88 AND 118);

CREATE TABLE interlude_profession_vars (
 character_id integer NOT NULL,
 quest_id integer NOT NULL,
 data jsonb NOT NULL CHECK (jsonb_typeof(data)='object'),
 PRIMARY KEY(character_id,quest_id),
 FOREIGN KEY(character_id,quest_id) REFERENCES interlude_quests(character_id,quest_id) ON DELETE CASCADE
);

CREATE TABLE interlude_profession_pet_skills (
 control_id integer NOT NULL REFERENCES interlude_profession_pets(control_id) ON DELETE CASCADE,
 skill_id integer NOT NULL,
 skill_rank integer NOT NULL DEFAULT 1 CHECK (skill_rank>0),
 paused_ms bigint NOT NULL DEFAULT 0,
 until_ms bigint NOT NULL,
 PRIMARY KEY(control_id,skill_id)
);

-- +goose Down
SET LOCAL lock_timeout = '3s';
-- Refuse to discard progress, including a stored alternate class.
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE interlude_classes, interlude_profession_vars, interlude_profession_pet_skills IN ACCESS EXCLUSIVE MODE;
 IF EXISTS (SELECT FROM interlude_classes WHERE class_id BETWEEN 88 AND 116 OR class_id IN (2,3,6,8,9,12,13,14,16,17,20,21,23,24,27,28,30,33,34,36,37,40,41,43,46,48,51,52))
 OR EXISTS (SELECT FROM interlude_profession_vars)
 OR EXISTS (SELECT FROM interlude_profession_pet_skills) THEN
  RAISE EXCEPTION 'Archive profession progress before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE interlude_profession_pet_skills, interlude_profession_vars;
-- Restoring the previous constraint also rejects active advanced characters.
ALTER TABLE interlude_characters DROP CONSTRAINT interlude_characters_class_id_check,
 ADD CONSTRAINT interlude_characters_class_id_check CHECK
 (class_id IN (0,1,4,5,7,10,11,15,18,19,22,25,26,29,31,32,35,38,39,42,44,45,47,49,50,53,54,55,56,57,117,118));
