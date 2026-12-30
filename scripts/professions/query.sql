-- name: ReadVars :many
SELECT quest_id, data FROM interlude_profession_vars WHERE character_id=$1;

-- name: WriteVars :exec
INSERT INTO interlude_profession_vars(character_id,quest_id,data) VALUES ($1,$2,$3)
ON CONFLICT(character_id,quest_id) DO UPDATE SET data=excluded.data;

-- name: ActivePet :one
SELECT * FROM interlude_profession_pets WHERE character_id=$1 AND active FOR UPDATE;

-- name: CallPet :one
INSERT INTO interlude_profession_pets(control_id,character_id,item_id,xp,hp,mp,fed,owner_name,active,before_xp,until_ms,x,y,z)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,true,0,0,0,0,0)
ON CONFLICT(control_id) DO UPDATE SET active=true
WHERE interlude_profession_pets.owner_name=excluded.owner_name AND NOT interlude_profession_pets.active AND interlude_profession_pets.character_id=excluded.character_id
AND interlude_profession_pets.item_id=excluded.item_id
RETURNING *;

-- name: SavePet :execrows
UPDATE interlude_profession_pets SET xp=$1,before_xp=$2,hp=$3,mp=$4,fed=$5,active=$6,until_ms=$7,x=$8,y=$9,z=$10
WHERE control_id=$11 AND character_id=$12 AND active;

-- name: DeadPets :many
SELECT * FROM interlude_profession_pets WHERE active AND hp=0;

-- name: PetControls :many
SELECT p.control_id,p.item_id,p.xp,EXISTS(SELECT 1 FROM interlude_profession_pet_items i WHERE i.control_id=p.control_id) AS carrying FROM interlude_profession_pets p WHERE p.character_id=$1;

-- name: PetBag :many
SELECT * FROM interlude_profession_pet_items WHERE control_id=$1 ORDER BY object_id;

-- name: AddPetItem :one
INSERT INTO interlude_profession_pet_items(control_id,item_id,quantity)
VALUES ($1,$2,$3) RETURNING object_id;

-- name: ResizePetStack :execrows
UPDATE interlude_profession_pet_items SET quantity=sqlc.arg(amount)
WHERE control_id=$1 AND object_id=$2 AND quantity=$3;

-- name: RemovePetStack :execrows
DELETE FROM interlude_profession_pet_items WHERE control_id=$1 AND object_id=$2 AND quantity=$3;

-- name: UnequipPet :exec
UPDATE interlude_profession_pet_items SET slot=-1 WHERE control_id=$1 AND slot=$2;

-- name: EquipPet :execrows
UPDATE interlude_profession_pet_items SET slot=$3 WHERE control_id=$1 AND object_id=$2 AND slot=-1 AND quantity=1;

-- name: PetSkills :many
UPDATE interlude_profession_pet_skills SET
 until_ms=CASE WHEN paused_ms=0 THEN until_ms ELSE $2::bigint+greatest(0,until_ms-paused_ms) END,
 paused_ms=0 WHERE control_id=$1 RETURNING skill_id,until_ms,skill_rank;

-- name: PausePetSkills :exec
UPDATE interlude_profession_pet_skills SET paused_ms=$2 WHERE control_id=$1 AND paused_ms=0;

-- name: ClearPetSkills :exec
DELETE FROM interlude_profession_pet_skills WHERE control_id=$1;

-- name: StorePetSkill :exec
INSERT INTO interlude_profession_pet_skills(control_id,skill_id,until_ms) VALUES($1,$2,$3)
ON CONFLICT(control_id,skill_id) DO UPDATE SET paused_ms=0,until_ms=excluded.until_ms;

-- name: ClearPetArea :exec
DELETE FROM interlude_profession_pet_skills WHERE control_id=$1 AND skill_id IN (4036,4172,4182,4183,4184,4197,5117,5196,5197,5198,5199);

-- name: StorePetArea :exec
INSERT INTO interlude_profession_pet_skills(control_id,skill_id,skill_rank,until_ms) VALUES($1,$2,$3,$4)
ON CONFLICT(control_id,skill_id) DO UPDATE SET paused_ms=0, skill_rank=excluded.skill_rank,until_ms=excluded.until_ms;
