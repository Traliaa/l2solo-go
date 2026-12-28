-- +goose Up
-- CT0 RaidBossSpawnManager uses absolute epoch milliseconds. Minion tasks
-- belong only to the current boss instance and do not survive restart.
CREATE TABLE interlude_raid_timers (
 boss_id integer PRIMARY KEY CHECK (boss_id > 0),
 respawn_ms bigint NOT NULL CHECK (respawn_ms > 0)
);
-- +goose Down
-- Archive active deadlines before downgrade to avoid premature respawns.
DROP TABLE interlude_raid_timers;
