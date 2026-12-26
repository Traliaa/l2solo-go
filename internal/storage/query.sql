-- name: Current :one
SELECT revision, agents, paused FROM settings WHERE id;
-- name: Save :one
WITH updated AS (
 UPDATE settings SET agents=$1, paused=$2, revision=revision+1
 WHERE id AND settings.revision=$3 RETURNING revision, agents, paused
)
INSERT INTO changes(revision,agents,paused,actor)
SELECT revision,agents,paused,sqlc.arg(actor)::text FROM updated RETURNING revision;
-- name: History :many
SELECT * FROM changes ORDER BY revision DESC LIMIT 10;

-- name: CreatePlayer :execrows
WITH added AS (
 INSERT INTO player_accounts(username, password_hash) VALUES ($1, $2)
 ON CONFLICT (username) DO NOTHING RETURNING username
)
INSERT INTO directory_events(actor, action, target)
SELECT sqlc.arg(actor)::text, 'create', username FROM added;

-- name: ReserveAttempt :one
UPDATE player_accounts SET
    attempts = CASE WHEN window_start <= now() - interval '1 minute' THEN 1 ELSE attempts + 1 END,
    window_start = CASE WHEN window_start <= now() - interval '1 minute' THEN now() ELSE window_start END
WHERE username=$1 AND NOT disabled
  AND (attempts < 5 OR window_start <= now() - interval '1 minute')
RETURNING password_hash, revision;

-- name: ListServers :many
SELECT id, name, host(address)::text AS address, port, online FROM game_servers ORDER BY id;

-- name: AddServer :exec
WITH added AS (
 INSERT INTO game_servers(id, name, address, port)
 VALUES ($1,$2,sqlc.arg(ip)::text::inet,$3) RETURNING name
)
INSERT INTO directory_events(actor, action, target)
SELECT sqlc.arg(actor)::text, 'server', name FROM added;

-- name: IssueLogin :execrows
INSERT INTO player_sessions(username,digest,expires_at,account_revision)
SELECT username,sqlc.arg(digest)::bytea,now()+interval '2 minutes',a.revision
FROM player_accounts a WHERE a.username=$1 AND NOT a.disabled AND a.password_hash=$2 AND a.revision=sqlc.arg(revision) FOR UPDATE
ON CONFLICT (username) DO UPDATE SET
    digest=excluded.digest,expires_at=excluded.expires_at,server_id=NULL,account_revision=excluded.account_revision;

-- name: SelectServer :execrows
UPDATE player_sessions s SET server_id=sqlc.arg(target)::integer,
    digest=sqlc.arg(new_digest)::bytea, expires_at=now()+interval '30 seconds'
WHERE s.digest=sqlc.arg(old_digest)::bytea AND s.server_id IS NULL AND s.expires_at>now()
  AND EXISTS (SELECT 1 FROM game_servers WHERE id=sqlc.arg(target) AND online)
  AND EXISTS (SELECT 1 FROM player_accounts a WHERE a.username=s.username AND NOT a.disabled AND a.revision=s.account_revision);

-- name: Redeem :one
DELETE FROM player_sessions s WHERE s.digest=$1 AND s.server_id=sqlc.arg(target)::integer
  AND s.expires_at>now()
  AND EXISTS (SELECT 1 FROM game_servers g WHERE g.id=s.server_id AND g.online)
  AND EXISTS (SELECT 1 FROM player_accounts a WHERE a.username=s.username AND NOT a.disabled AND a.revision=s.account_revision)
RETURNING s.username;

-- name: DirectoryPlayers :many
SELECT username,disabled,revision FROM player_accounts
WHERE username > sqlc.arg(cursor_name)::text
  AND strpos(username, sqlc.arg(fragment)::text) > 0
  AND (sqlc.arg(status_filter)::text = '' OR disabled = (sqlc.arg(status_filter)::text = 'blocked'))
ORDER BY username LIMIT 51;

-- name: DirectoryEvents :many
SELECT action,target,created_at FROM directory_events ORDER BY event_id DESC LIMIT 10;

-- name: ChangeBlock :execrows
WITH changed AS (
 UPDATE player_accounts SET disabled=sqlc.arg(blocked), revision=revision+1
 WHERE username=sqlc.arg(player) AND revision=sqlc.arg(expected)
   AND disabled<>sqlc.arg(blocked)
 RETURNING username,disabled
)
INSERT INTO directory_events(actor,action,target)
SELECT sqlc.arg(actor)::text, CASE WHEN disabled THEN 'block' ELSE 'unblock' END, username FROM changed;
