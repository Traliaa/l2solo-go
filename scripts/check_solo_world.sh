#!/bin/sh
# One short-lived cluster with an ephemeral loopback port and private password.
set -eu
if [ "${1:-}" = automatic ]; then
    TEST_PRIVATE_AUTOMATIC=1 go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestAutomaticRecovery$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = combined ]; then
    TEST_PRIVATE_COMBINED=1 go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestCombinedFailover$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = solo ]; then
    TEST_PRIVATE_SOLO=1 go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestSoloPickupFailover$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = partition ]; then
    TEST_PRIVATE_PARTITION=1 go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestPartitionHunt$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = live ]; then
    TEST_PRIVATE_PG_LIVE=1 go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestLiveHuntFailover$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = failover ]; then
    TEST_PRIVATE_PG_FAILOVER=1 go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestJournalFailover$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = pgcrash ]; then
    TEST_PRIVATE_PG_CRASH=1 go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestJournalPostgresCrash$' ./internal/interlude
    exit 0
fi
dir=$(mktemp -d /tmp/ct0-solo.XXXXXXXX)
trap 'if [ -f "$dir/db/postmaster.pid" ]; then pg_ctl -D "$dir/db" -m fast stop; fi; rm -rf "$dir"' EXIT
port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
python3 -c 'import secrets; print(secrets.token_hex(24))' >"$dir/pass"
initdb -D "$dir/db" -U solo --pwfile="$dir/pass" -A scram-sha-256 -E UTF8 --locale=C >/dev/null
pg_ctl -D "$dir/db" -o "-k $dir -h 127.0.0.1 -p $port" -l "$dir/log" start
dsn="postgres://solo:$(cat "$dir/pass")@127.0.0.1:$port/postgres?sslmode=disable"
case "${1:-}" in
    trio) TEST_TRIO_DB="$dsn" go test -race -v -count=1 -run "^TestWorldOneTrio$" ./internal/interlude; exit 0 ;;
    managed) export TEST_MANAGED_DB="$dsn"; scenario=TestManagedBots ;;
    panel) TEST_DATABASE_URL="$dsn" go test -race -v -count=1 -run '^TestPostgres$' ./cmd/l2solo; exit 0 ;;
    spoil-guards) export TEST_SPOIL_GUARDS_DB="$dsn"; scenario=TestSpoilGuards ;;
    spoil-crash) export TEST_LOOT_JOURNAL_DB="$dsn"; scenario=TestSpoilCrash ;;
    kill-crash) export TEST_LOOT_JOURNAL_DB="$dsn"; scenario=TestKillCrash ;;
    player-crash) export TEST_LOOT_JOURNAL_DB="$dsn" TEST_PLAYER_KILLS=1; scenario=TestVisibleCrash ;;
    game-crash) export TEST_LOOT_JOURNAL_DB="$dsn"; scenario=TestVisibleCrash ;;
    solo-recovery) export TEST_SOLO_RECOVERY_DB="$dsn"; scenario=TestSoloRecovery ;;
    journal) export TEST_LOOT_JOURNAL_DB="$dsn"; scenario=TestLootJournal ;;
    goods) export TEST_PARTY_GOODS_DB="$dsn"; scenario=TestPartyGoods ;;
    coins) export TEST_PARTY_COINS_DB="$dsn"; scenario=TestPartyCoins ;;
    writes) export TEST_BOT_WRITES_DB="$dsn"; scenario=TestBotWorldWrites ;;
    recovery) export TEST_BOT_RECOVERY_DB="$dsn"; scenario=TestBotHuntRecovery ;;
    *) scenario= ;;
esac
if [ -n "$scenario" ]; then
    go test -tags 'localdev botworldtest' -race -v -count=1 -run "^$scenario\$" ./internal/interlude
    exit 0
fi
if [ "${1:-}" = mixed ]; then
    export TEST_GOODS_SCALE_DB="$dsn"
    go test -tags 'localdev botworldtest' -v -count=1 -run '^TestPopulationScale$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = scale ]; then
    unset TEST_GOODS_SCALE_DB
    export TEST_POPULATION_SCALE_DB="$dsn"
    go test -tags 'localdev botworldtest' -v -count=1 -run '^TestPopulationScale$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = population ]; then
    export TEST_POPULATION_DB="$dsn"
    go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestLocalPopulation$' ./internal/interlude
    exit 0
fi
if [ "${1:-}" = party ]; then
    export TEST_SQUAD_DB="$dsn"
    go test -tags 'localdev botworldtest' -race -v -count=1 -run '^TestLocalSquad$' ./internal/interlude
    exit 0
fi
export TEST_SOLO_WORLD_DB="$dsn"
go test -tags 'localdev botworldtest' -race -v -count=1 -run '^Test(LocalSoloPresence|SoloLootVisibility|SoloObserverVisibility|LocalPartnerVeto|LocalPartnerRecruit)$' ./internal/interlude
