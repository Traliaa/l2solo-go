-- name: Current :one
SELECT revision, agents, paused FROM settings WHERE id;
-- name: Save :one
WITH updated AS (
 UPDATE settings SET agents=$1, paused=$2, revision=revision+1
 WHERE id AND settings.revision=$3 RETURNING revision, agents, paused
)
INSERT INTO changes(revision,agents,paused)
SELECT revision,agents,paused FROM updated RETURNING revision;
-- name: History :many
SELECT * FROM changes ORDER BY revision DESC LIMIT 10;
