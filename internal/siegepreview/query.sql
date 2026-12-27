-- name: CreateBattle :exec
INSERT INTO siege_preview.battles(castle,starts,owner_id,state) VALUES ($1,$2,$3,$4);

-- name: ReadBattle :one
SELECT version,owner_id,finished,state FROM siege_preview.battles WHERE castle=$1 AND starts=$2;

-- name: AdvanceBattle :one
UPDATE siege_preview.battles SET version=version+1, owner_id=$1, finished=$2, state=$3
WHERE castle=$4 AND starts=$5 AND version=$6 AND NOT finished RETURNING version;

-- name: RecordResult :exec
INSERT INTO siege_preview.results(castle, starts, version, at_ms, former, winner, finished)
VALUES ($1,$2,$3,$4,$5,$6,$7);

-- name: Results :many
SELECT * FROM siege_preview.results WHERE castle=$1 AND starts=$2 ORDER BY version;
