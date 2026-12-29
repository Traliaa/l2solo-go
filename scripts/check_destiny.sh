#!/bin/sh
# Run only against a fresh, private PostgreSQL cluster.
set -eu
: "${TEST_DESTINY:?Use the private pack from prepare_destiny.py}"
: "${CT0_ITEMS_JSON:?Set CT0_ITEMS_JSON to the verified catalog}"
test -s "$TEST_DESTINY/data/destiny.json"
dir=$(mktemp -d /tmp/ct0-destiny.XXXXXXXX)
trap 'if [ -f "$dir/db/postmaster.pid" ]; then pg_ctl -D "$dir/db" -m fast stop; fi; rm -rf "$dir"' EXIT
initdb -D "$dir/db" -A trust -E UTF8 --locale=C >/dev/null
pg_ctl -D "$dir/db" -o "-k $dir -c listen_addresses='' -p 56495" -l "$dir/log" start
export TEST_QUEST404_DB="host=$dir port=56495 dbname=postgres sslmode=disable"
export CT0_REQUIRE_JSON=1 CT0_STARTER_ZONES=1
goose -dir migrations postgres "$TEST_QUEST404_DB" up
goose -dir migrations postgres "$TEST_QUEST404_DB" down-to 48
goose -dir migrations postgres "$TEST_QUEST404_DB" up
# Run the actual startup predicate with the installation role's column grant.
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" <<'SQL'
CREATE ROLE slot_probe NOLOGIN;
GRANT SELECT, INSERT, UPDATE(slot), DELETE ON interlude_profession_pet_items TO slot_probe;
GRANT SELECT, INSERT, UPDATE ON interlude_profession_pets TO slot_probe;
GRANT INSERT, DELETE ON interlude_items TO slot_probe;
SQL
probe_pet_access() {
  { echo 'SET ROLE slot_probe;'; sed -n '/^-- name: PetStorageAccess /,/;/p' internal/storage/query.sql; } |
    psql -XqAt -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB"
}
test "$(probe_pet_access)" = t
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c 'REVOKE UPDATE(slot) ON interlude_profession_pet_items FROM slot_probe'
test "$(probe_pet_access)" = f
go test -race -v -count=1 -run '^TestDestiny' ./internal/interlude
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" <<'SQL'
INSERT INTO player_accounts(username,password_hash,disabled) VALUES ('seal_probe','fixture',true);
WITH owner AS (
 INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,xp,sp)
 VALUES ('seal_probe',0,'Sealprobe',57,0,0,0,0,0,0) RETURNING object_id
)
INSERT INTO interlude_cabal SELECT object_id,'dusk' FROM owner;
INSERT INTO interlude_bags SELECT object_id FROM interlude_characters WHERE owner_name='seal_probe';
WITH collar AS (
 INSERT INTO interlude_items(character_id,item_id,quantity)
 SELECT object_id,2375,1 FROM interlude_characters WHERE owner_name='seal_probe' RETURNING *
)
INSERT INTO interlude_profession_pets SELECT object_id,'seal_probe',character_id,item_id,0,0,0,1,1,true,1,0,0,0 FROM collar;
INSERT INTO interlude_profession_pet_items(control_id,item_id,quantity)
SELECT control_id,2505,1 FROM interlude_profession_pets WHERE owner_name='seal_probe';
SQL
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/gear.log" 2>&1; then
    echo "Unexpected downgrade of populated pet gear" >&2
    exit 1
fi
grep -q 'Archive pet gear' "$dir/gear.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "DELETE FROM interlude_profession_pet_items WHERE control_id IN (SELECT control_id FROM interlude_profession_pets WHERE owner_name='seal_probe')"
goose -dir migrations postgres "$TEST_QUEST404_DB" down-to 54
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/pet.log" 2>&1; then
    echo "Unexpected downgrade of populated pet state" >&2
    exit 1
fi
grep -q 'Archive pet state' "$dir/pet.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "DELETE FROM interlude_items WHERE character_id IN (SELECT object_id FROM interlude_characters WHERE owner_name='seal_probe')"
goose -dir migrations postgres "$TEST_QUEST404_DB" down-to 53
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/cabal.log" 2>&1; then
    echo "Unexpected downgrade of populated cabal" >&2
    exit 1
fi
grep -q 'Archive cabal membership' "$dir/cabal.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "DELETE FROM interlude_characters WHERE owner_name='seal_probe'"
goose -dir migrations postgres "$TEST_QUEST404_DB" down-to 52
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "INSERT INTO interlude_castles(castle,start_at,mercenaries) VALUES (9,now(),'[{}]')"
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/defences.log" 2>&1; then
    echo "Unexpected downgrade of populated castle defences" >&2
    exit 1
fi
grep -q 'Archive castle defences' "$dir/defences.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "DELETE FROM interlude_castles WHERE castle=9"
goose -dir migrations postgres "$TEST_QUEST404_DB" down
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "INSERT INTO interlude_castles(castle,start_at,phase) VALUES (9,now(),1)"
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/phase.log" 2>&1; then
    echo "Unexpected downgrade of active siege storage" >&2
    exit 1
fi
grep -q 'Archive siege sides' "$dir/phase.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "DELETE FROM interlude_castles WHERE castle=9"
goose -dir migrations postgres "$TEST_QUEST404_DB" down-to 50
# A populated slot must make the downgrade refuse data loss.
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" <<'SQL'
INSERT INTO player_accounts(username,password_hash,disabled) VALUES ('rollback_probe','fixture',true);
WITH owner AS (
 INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,xp,sp)
 VALUES ('rollback_probe',0,'Rollback',57,0,0,0,0,0,0) RETURNING object_id
)
INSERT INTO interlude_classes SELECT object_id,0,true,57,0,0,'[]'::jsonb FROM owner;
INSERT INTO interlude_clans(leader,name) SELECT object_id,'ProbeClan' FROM interlude_characters WHERE owner_name='rollback_probe';
SQL
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/clan.log" 2>&1; then
    echo "Unexpected downgrade of populated clan storage" >&2
    exit 1
fi
grep -q 'Archive clan and siege state' "$dir/clan.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "DELETE FROM interlude_clans WHERE name='ProbeClan'"
goose -dir migrations postgres "$TEST_QUEST404_DB" down
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/down.log" 2>&1; then
    echo "Unexpected downgrade of populated subclass storage" >&2
    exit 1
fi
grep -q 'Archive and migrate class and quest progress' "$dir/down.log"
test "$(psql -XAt "$TEST_QUEST404_DB" -c 'SELECT count(*) FROM interlude_classes')" = 1
echo "Verified downgrade protection"
