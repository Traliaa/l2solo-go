#!/usr/bin/env bash
# Run only from repository root with locally supplied private rule fixtures.
set -euo pipefail
: "${1:?path to the local 0.1.27 patch ZIP}"
unset PGHOST PGHOSTADDR PGSERVICE PGPORT PGDATABASE PGUSER GOOSE_DBSTRING GOOSE_DRIVER PGOPTIONS
tmp=$(mktemp -d /tmp/ct0-professions.XXXXXXXX)
trap 'if [[ -f "$tmp/db/postmaster.pid" ]]; then pg_ctl -D "$tmp/db" -m fast -w stop || exit 1; fi; rm -rf "$tmp"' EXIT
export LW_TRIAL_FIXTURES="$tmp/private" LW_SAGA_FIXTURES="$tmp/private"
python3 scripts/professions/compile_trials.py "$1" "$tmp/private"
initdb -D "$tmp/db" -U postgres -A trust --locale=C -E UTF8 >/dev/null
pg_ctl -D "$tmp/db" -l "$tmp/log" -o "-k $tmp -h ''" -w start
export LW_TEST_SOCKET="$tmp"
dsn="host=$tmp user=postgres dbname=postgres sslmode=disable"
goose -dir migrations postgres "$dsn" up
psql -X -v ON_ERROR_STOP=1 "$dsn" <<'SQL'
-- Test database only. Do not expand the production set of readable classes.
ALTER TABLE interlude_characters DROP CONSTRAINT interlude_characters_class_id_check,
 ADD CONSTRAINT interlude_characters_class_id_check CHECK
 (class_id BETWEEN 0 AND 52 OR class_id BETWEEN 88 AND 116);
CREATE TABLE trial_test_choice(character_id int PRIMARY KEY REFERENCES interlude_characters ON DELETE CASCADE, master int, action int, target int);
CREATE TABLE trial_test_vars(character_id int REFERENCES interlude_characters ON DELETE CASCADE,
 quest_id int, vars jsonb NOT NULL, PRIMARY KEY(character_id,quest_id));
SQL
psql -X -v ON_ERROR_STOP=1 "$dsn" -f scripts/professions/state.sql
go test -count=1 -race -v ./internal/interlude/profession
if [[ -n "${TEST_CT0_0127:-}" ]]; then
 go test -count=1 -race -v -run '^Test(Profession(Entry|Population)|Career.*)$' ./internal/interlude
fi
