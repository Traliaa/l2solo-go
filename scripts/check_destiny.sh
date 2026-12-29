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
probe_profession_access() {
  { echo 'SET ROLE slot_probe;'; sed -n '/^-- name: ProfessionStorageAccess /,/;/p' internal/storage/query.sql; } |
    psql -XqAt -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB"
}
test "$(probe_profession_access)" = f
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" <<'SQL'
GRANT UPDATE(class_id) ON interlude_characters TO slot_probe;
GRANT UPDATE(slot,quantity) ON interlude_profession_pet_items TO slot_probe;
GRANT SELECT, INSERT, UPDATE(data) ON interlude_profession_vars TO slot_probe;
GRANT SELECT, INSERT, UPDATE(skill_rank,paused_ms,until_ms), DELETE ON interlude_profession_pet_skills TO slot_probe;
SQL
test "$(probe_profession_access)" = t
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
UPDATE interlude_characters SET class_id=91 WHERE owner_name='seal_probe';
DO $$
BEGIN
 BEGIN
  UPDATE interlude_characters SET class_id=58 WHERE owner_name='seal_probe';
  RAISE EXCEPTION 'accepted unused class id';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
END $$;
WITH manacles AS (
 INSERT INTO interlude_items(character_id,item_id,quantity)
 SELECT object_id,4425,1 FROM interlude_characters WHERE owner_name='seal_probe' RETURNING object_id
)
INSERT INTO interlude_sin_eaters(control_id,initial_level,xp) SELECT object_id,80,0 FROM manacles;
SQL
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/level80.log" 2>&1; then
    echo "Downgraded an active level 80 penance" >&2
    exit 1
fi
grep -q interlude_sin_eaters_initial_level_check "$dir/level80.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" <<'SQL'
DO $$
BEGIN
 IF NOT EXISTS (SELECT FROM interlude_sin_eaters WHERE initial_level=80) THEN
  RAISE EXCEPTION 'missing original level after failed downgrade';
 END IF;
 BEGIN
  UPDATE interlude_sin_eaters SET initial_level=81 WHERE initial_level=80;
  RAISE EXCEPTION 'accepted level 81';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
END $$;
DELETE FROM interlude_items WHERE item_id=4425 AND character_id IN
 (SELECT object_id FROM interlude_characters WHERE owner_name='seal_probe');
SQL
goose -dir migrations postgres "$TEST_QUEST404_DB" down
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/class.log" 2>&1; then
    echo "Downgraded an active Hell Knight" >&2
    exit 1
fi
grep -q interlude_characters_class_id_check "$dir/class.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" <<'SQL'
UPDATE interlude_characters SET class_id=57 WHERE owner_name='seal_probe';
INSERT INTO interlude_profession_pet_skills(control_id,skill_id,until_ms)
 SELECT control_id,4036,1 FROM interlude_profession_pets WHERE owner_name='seal_probe';
SQL
if goose -dir migrations postgres "$TEST_QUEST404_DB" down >"$dir/progress.log" 2>&1; then
    echo "Downgraded with stored pet effects" >&2
    exit 1
fi
grep -q 'Archive profession progress' "$dir/progress.log"
psql -X -v ON_ERROR_STOP=1 "$TEST_QUEST404_DB" -c "DELETE FROM interlude_profession_pet_skills WHERE control_id IN (SELECT control_id FROM interlude_profession_pets WHERE owner_name='seal_probe')"
goose -dir migrations postgres "$TEST_QUEST404_DB" down-to 55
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
