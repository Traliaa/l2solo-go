#!/bin/sh
# Exercise the CT0 game handlers in an isolated PostgreSQL 17 cluster.
# Use the shipped migrations and the normal Artisan to Warsmith transfer.
set -eu
: "${TEST_CT0_CRAFT:?Set TEST_CT0_CRAFT to the private CT0 JSON pack}"
: "${CT0_ITEMS_JSON:?Set CT0_ITEMS_JSON to the verified item catalog}"
dir=$(mktemp -d /tmp/ct0-craft.XXXXXXXX)
trap 'if [ -f "$dir/db/postmaster.pid" ]; then pg_ctl -D "$dir/db" -m fast stop; fi; rm -rf "$dir"' EXIT
initdb -D "$dir/db" -A trust -E UTF8 --locale=C >/dev/null
pg_ctl -D "$dir/db" -o "-k $dir -c listen_addresses='' -p 56495" -l "$dir/log" start
export TEST_QUEST404_DB="host=$dir port=56495 dbname=postgres sslmode=disable"
goose -dir migrations postgres "$TEST_QUEST404_DB" up
export CT0_REQUIRE_JSON=1 CT0_STARTER_ZONES=1
export TEST_CT0_417="$TEST_CT0_CRAFT" TEST_CT0_418="$TEST_CT0_CRAFT"
export TEST_DWARF_PATHS="$TEST_CT0_CRAFT"
go test -race -v -count=1 -run '^Test(DwarfCraftWorld|WorkshopWorld|DwarfProfessionsWorld|Paths417World|ArtisanWorld|EnchantAudit|PvPMatchWorld)$' ./internal/interlude
