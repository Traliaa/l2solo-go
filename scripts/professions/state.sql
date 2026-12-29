-- Optional lab schema only. Run after the ordinary migrations.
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
