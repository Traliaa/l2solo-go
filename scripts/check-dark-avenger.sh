#!/usr/bin/env bash
# From repository root. No connection to an existing PostgreSQL server.
set -euo pipefail
: "${TEST_CT0_0127:?}" "${CT0_ITEMS_JSON:?}" "${TEST_ADVANCED_DIR:?}" "${CT0_PALADIN_DIR:?}" "${TEST_QUEST402_PAGES:?}" "${TEST_QUEST212_PAGES:?}"
unset CT0_ADVANCED_DIR PGHOSTADDR PGSERVICE PGPORT PGDATABASE PGUSER GOOSE_DBSTRING GOOSE_DRIVER TEST_TRIAL_PAID CT0_QUEST212_DIR CT0_QUEST212_PAUSED
tmp=$(mktemp -d /tmp/ct0-dark.XXXXXXXX)
trap 'if [[ -f "$tmp/db/postmaster.pid" ]]; then pg_ctl -D "$tmp/db" -m fast -w stop || exit 1; fi; rm -rf "$tmp"' EXIT
initdb -D "$tmp/db" -U postgres -A trust --locale=C -E UTF8 >/dev/null
pg_ctl -D "$tmp/db" -l "$tmp/log" -o "-k $tmp -h ''" -w start
export TEST_CT0_REWARD_DB="host=$tmp user=postgres dbname=postgres sslmode=disable"
export TEST_QUEST404_DB="$TEST_CT0_REWARD_DB" CT0_REQUIRE_JSON=1 TEST_DARK_AVENGER=1
goose -dir migrations postgres "$TEST_CT0_REWARD_DB" up
# Preserve the real class predicate and permit only classes 6 and 13 in addition.
psql -X -v ON_ERROR_STOP=1 "$TEST_CT0_REWARD_DB" <<'SQL'
DO $$
DECLARE original text;
BEGIN
 SELECT pg_get_expr(conbin,conrelid) INTO STRICT original FROM pg_constraint
 WHERE conrelid='interlude_characters'::regclass AND conname='interlude_characters_class_id_check';
 EXECUTE format('ALTER TABLE interlude_characters DROP CONSTRAINT interlude_characters_class_id_check,
 ADD CONSTRAINT interlude_characters_class_id_check CHECK ((%s) OR class_id IN (6,13))',original);
END $$;
SQL
CT0_PALADIN_DIR='' go test -race -v -count=1 -run '^TestKnightWorldPostgres$' ./internal/interlude
go test -race -v -count=1 -run '^Test(Witch|Scholar|NecromancerWorld|DutyWorldPostgres)' ./internal/interlude
