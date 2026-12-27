-- +goose Up
CREATE TABLE interlude_quests (
 character_id integer NOT NULL REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 quest_id integer NOT NULL CHECK (quest_id > 0),
 -- 0 abandoned, -1 completed, positive values are QuestState conditions.
 stage integer NOT NULL CHECK (stage >= -1),
 PRIMARY KEY (character_id,quest_id)
);
-- +goose Down
-- Restore inventory and quest states together to prevent duplicate rewards.
DROP TABLE interlude_quests;
