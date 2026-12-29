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
SELECT id, name, host(address)::text AS address, port,
 CASE WHEN reported_at IS NULL THEN online ELSE (runtime_state='online' AND reported_at>now()-interval '15 seconds') END::boolean AS online,
 chronicle,wanted,command_revision,
 CASE WHEN reported_at IS NULL THEN 'offline'
      WHEN reported_at<=now()-interval '15 seconds' THEN 'unavailable'
      ELSE runtime_state END::text AS state FROM game_servers ORDER BY id;

-- name: AddServer :exec
WITH added AS (
 INSERT INTO game_servers(id, name, address, port, chronicle)
 VALUES ($1,$2,sqlc.arg(ip)::text::inet,$3,sqlc.arg(chronicle)) RETURNING name
)
INSERT INTO directory_events(actor, action, target)
SELECT sqlc.arg(actor)::text, 'server', name FROM added;

-- name: IssueLogin :execrows
INSERT INTO player_sessions(username,digest,expires_at,account_revision)
SELECT username,sqlc.arg(digest)::bytea,now()+interval '2 minutes',a.revision
FROM player_accounts a WHERE a.username=$1 AND NOT a.disabled AND a.password_hash=$2 AND a.revision=sqlc.arg(revision) FOR UPDATE
ON CONFLICT (username) DO UPDATE SET
    digest=excluded.digest,expires_at=excluded.expires_at,server_id=NULL,avatar=NULL,account_revision=excluded.account_revision;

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

-- name: RenewWorld :one
UPDATE player_sessions s SET expires_at=now()+interval '2 minutes'
WHERE s.digest=$1 AND s.server_id IS NULL AND s.expires_at>now()
 AND EXISTS (SELECT 1 FROM player_accounts a WHERE a.username=s.username
             AND NOT a.disabled AND a.revision=s.account_revision)
RETURNING username, coalesce(avatar,'')::text AS current_name;

-- name: LeaveWorld :exec
DELETE FROM player_sessions WHERE digest=$1 AND server_id IS NULL;

-- name: EnterWorld :execrows
UPDATE player_sessions s SET avatar=sqlc.arg(chosen)::text
WHERE s.digest=$1 AND s.avatar IS NULL
AND EXISTS (SELECT 1 FROM avatars a WHERE a.name=sqlc.arg(chosen) AND a.owner_name=s.username);

-- name: Nearby :many
SELECT a.name,a.x,a.y FROM avatars a
JOIN player_sessions s ON s.avatar=a.name AND s.username=a.owner_name
JOIN player_accounts p ON p.username=s.username AND NOT p.disabled AND p.revision=s.account_revision
WHERE s.expires_at>now() AND s.server_id IS NULL AND a.name<>sqlc.arg(self)::text
AND a.x BETWEEN sqlc.arg(cx)::integer-8 AND sqlc.arg(cx)::integer+8
AND a.y BETWEEN sqlc.arg(cy)::integer-8 AND sqlc.arg(cy)::integer+8
ORDER BY a.name LIMIT 100;

-- name: Avatars :many
SELECT name,x,y,hp,xp,shards FROM avatars WHERE owner_name=$1 ORDER BY slot;

-- name: NewAvatar :execrows
INSERT INTO avatars(owner_name,name,slot)
SELECT $1,$2,i FROM generate_series(1,4) AS slots(i)
WHERE NOT EXISTS (SELECT 1 FROM avatars a WHERE a.owner_name=$1 AND a.slot=i)
ORDER BY i LIMIT 1 ON CONFLICT DO NOTHING;

-- name: StepAvatar :one
UPDATE avatars SET x=x+sqlc.arg(dx)::integer,y=y+sqlc.arg(dy)::integer
WHERE owner_name=$1 AND name=$2
 AND x+sqlc.arg(dx)::integer BETWEEN -64 AND 64
 AND y+sqlc.arg(dy)::integer BETWEEN -64 AND 64
RETURNING name,x,y,hp,xp,shards;

-- name: VisibleCreatures :many
SELECT name,x,y,hp,revision FROM creatures
WHERE available_at <= now()
 AND x BETWEEN sqlc.arg(cx)::integer-8 AND sqlc.arg(cx)::integer+8
 AND y BETWEEN sqlc.arg(cy)::integer-8 AND sqlc.arg(cy)::integer+8
ORDER BY name;

-- name: Strike :one
UPDATE creatures c SET
 hp=CASE WHEN c.hp=1 THEN 3 ELSE c.hp-1 END,
 revision=c.revision+1,
 available_at=CASE WHEN c.hp=1 THEN now()+interval '30 seconds' ELSE c.available_at END
FROM avatars a
WHERE a.name=sqlc.arg(hero) AND a.owner_name=sqlc.arg(player)
 AND c.name=sqlc.arg(target) AND c.revision=sqlc.arg(expected)
 AND c.available_at<=now() AND abs(a.x-c.x)+abs(a.y-c.y)<=1
RETURNING (c.available_at>now())::boolean AS defeated;

-- name: ResolveStrike :one
UPDATE avatars SET
 xp=xp+CASE WHEN sqlc.arg(won)::boolean THEN 5 ELSE 0 END,
 shards=shards+CASE WHEN sqlc.arg(won)::boolean THEN 1 ELSE 0 END,
 x=CASE WHEN hp=1 AND NOT sqlc.arg(won)::boolean THEN 0 ELSE x END,
 y=CASE WHEN hp=1 AND NOT sqlc.arg(won)::boolean THEN 0 ELSE y END,
 hp=CASE WHEN sqlc.arg(won)::boolean THEN hp WHEN hp=1 THEN 4 ELSE hp-1 END
WHERE name=$1 AND owner_name=$2
RETURNING name,x,y,hp,xp,shards;

-- name: RestAtCamp :one
UPDATE avatars SET hp=4
WHERE name=$1 AND owner_name=$2 AND x=0 AND y=0
RETURNING name,x,y,hp,xp,shards;

-- name: DirectoryAccess :one
SELECT EXISTS (SELECT 1 FROM player_accounts
 WHERE username=$1 AND revision=$2 AND NOT disabled) AS allowed;

-- name: InterludeServers :many
SELECT id,host(address)::text AS address,port FROM game_servers
WHERE chronicle='interlude' AND id BETWEEN 1 AND 255 ORDER BY id;

-- name: InterludeCharacters :many
SELECT * FROM interlude_characters WHERE owner_name=$1 ORDER BY slot;

-- name: CreateInterludeCharacter :execrows
INSERT INTO interlude_characters (owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT DO NOTHING;

-- name: SaveInterludePosition :execrows
UPDATE interlude_characters SET pos_x=$1,pos_y=$2,pos_z=$3,heading=$4
WHERE object_id=$5 AND owner_name=$6;

-- name: BotSettings :one
SELECT revision, settings, credential, current_database()::text AS database_name,
       split_part(current_setting('server_version'), ' ', 1)::text AS server_version,
       (NOT pg_is_in_recovery() AND current_setting('transaction_read_only') = 'off'
         AND has_table_privilege('bot_profile','UPDATE'))::boolean AS can_update
FROM bot_profile WHERE singleton;

-- name: UpdateBotSettings :one
UPDATE bot_profile SET revision=revision+1,settings=$1,credential=$2,actor=$3,changed_at=now()
WHERE singleton AND revision=$4 RETURNING revision;

-- name: InitInterludeBag :exec
WITH claimed AS (
 INSERT INTO interlude_bags(character_id)
 SELECT ch.object_id FROM interlude_characters ch WHERE ch.owner_name=$1 AND ch.object_id=$2
 ON CONFLICT DO NOTHING RETURNING character_id
)
INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot)
SELECT c.character_id,i.item_id,i.quantity,i.equipped_slot FROM claimed c
CROSS JOIN jsonb_to_recordset(sqlc.arg(kit)::jsonb) i(item_id int,quantity int,equipped_slot int);

-- name: ListInterludeItems :many
SELECT i.* FROM interlude_items i JOIN interlude_characters c ON c.object_id=i.character_id
WHERE c.owner_name=$1 ORDER BY i.object_id;

-- name: ClearInterludeSlot :execrows
UPDATE interlude_items i SET equipped_slot=-1
FROM interlude_characters c WHERE c.object_id=i.character_id AND c.owner_name=$1 AND i.character_id=$2 AND i.equipped_slot=$3;

-- name: WearInterludeItem :execrows
UPDATE interlude_items i SET equipped_slot=$1
FROM interlude_characters c WHERE c.object_id=i.character_id AND c.owner_name=$2 AND i.character_id=$3 AND i.object_id=$4 AND i.equipped_slot=-1;

-- name: AwardInterlude :one
UPDATE interlude_characters SET xp=xp+sqlc.arg(gain_xp)::bigint, sp=sp+sqlc.arg(gain_sp)::integer
WHERE object_id=$1 AND owner_name=$2 AND sqlc.arg(gain_xp)::bigint>=0 AND sqlc.arg(gain_sp)::integer>=0
RETURNING xp,sp;

-- name: PickInterludeAdena :one
INSERT INTO interlude_items(character_id,item_id,quantity)
SELECT c.object_id,57,sqlc.arg(amount)::integer FROM interlude_characters c
WHERE c.object_id=$1 AND owner_name=$2 AND sqlc.arg(amount)::integer>0
ON CONFLICT(character_id,item_id) WHERE item_id=57
DO UPDATE SET quantity=interlude_items.quantity+excluded.quantity
RETURNING *;

-- name: StoreInterludeLoot :one
INSERT INTO interlude_items(character_id,item_id,quantity)
SELECT c.object_id,sqlc.arg(template_id)::integer,sqlc.arg(amount)::integer FROM interlude_characters c
WHERE c.object_id=$1 AND c.owner_name=$2 AND sqlc.arg(amount)::integer>0
RETURNING *;

-- name: AddInterludeStack :one
UPDATE interlude_items i SET quantity=i.quantity+sqlc.arg(amount)::integer
FROM interlude_characters c WHERE c.object_id=i.character_id AND i.character_id=$1
AND c.owner_name=$2 AND i.object_id=$3 AND i.item_id=$4 AND sqlc.arg(amount)::integer>0
RETURNING i.*;

-- name: ConsumeInterludePotion :execrows
UPDATE interlude_items i SET quantity=quantity-1
FROM interlude_characters c WHERE c.object_id=i.character_id AND i.character_id=$1
AND c.owner_name=$2 AND i.object_id=$3 AND i.item_id=1060 AND i.quantity=$4 AND i.quantity>1;

-- name: FinishInterludePotion :execrows
DELETE FROM interlude_items i USING interlude_characters c
WHERE c.object_id=i.character_id AND i.character_id=$1 AND c.owner_name=$2
AND i.object_id=$3 AND i.item_id=1060 AND i.quantity=1;

-- name: ReadTutorial :one
SELECT t.* FROM interlude_tutorial t JOIN interlude_characters c ON c.object_id=t.character_id
WHERE c.object_id=$1 AND c.owner_name=$2;

-- name: StartTutorial :execrows
INSERT INTO interlude_tutorial(character_id,stage)
SELECT object_id,1 FROM interlude_characters WHERE object_id=$1 AND owner_name=$2
ON CONFLICT DO NOTHING;

-- name: AdvanceTutorial :execrows
UPDATE interlude_tutorial t SET stage=sqlc.arg(next_stage),guide_reward=sqlc.arg(next_guide)
FROM interlude_characters c WHERE t.character_id=c.object_id AND c.object_id=$1 AND c.owner_name=$2
AND t.stage=sqlc.arg(previous_stage) AND t.guide_reward=sqlc.arg(previous_guide);

-- name: TakeTutorialItem :execrows
DELETE FROM interlude_items i USING interlude_characters c
WHERE c.object_id=i.character_id AND c.object_id=$1 AND c.owner_name=$2
AND i.item_id=$3 AND i.equipped_slot=-1 AND (i.item_id=6353 OR i.quantity=1);

-- name: SpendStack :execrows
UPDATE interlude_items i SET quantity=i.quantity-sqlc.arg(amount)::integer
FROM interlude_characters c WHERE c.object_id=i.character_id AND c.owner_name=$1 AND c.object_id=$2
AND i.object_id=$3 AND i.item_id=$4 AND i.quantity=$5 AND i.equipped_slot=-1
AND sqlc.arg(amount)::integer>0 AND i.quantity>sqlc.arg(amount)::integer;

-- name: RemoveStack :execrows
DELETE FROM interlude_items i USING interlude_characters c
WHERE c.object_id=i.character_id AND c.owner_name=$1 AND c.object_id=$2
AND i.object_id=$3 AND i.item_id=$4 AND i.quantity=$5 AND i.equipped_slot=-1;

-- name: LearnedSkills :many
SELECT s.* FROM interlude_training s JOIN interlude_characters c ON c.object_id=s.character_id
WHERE c.owner_name=$1 AND c.object_id=$2 ORDER BY s.skill_id;

-- name: TrainSkill :execrows
INSERT INTO interlude_training(character_id,skill_id,skill_level)
SELECT c.object_id,sqlc.arg(skill)::integer,sqlc.arg(rank)::integer FROM interlude_characters c
WHERE c.owner_name=$1 AND c.object_id=$2
ON CONFLICT(character_id,skill_id) DO UPDATE SET skill_level=excluded.skill_level
WHERE interlude_training.skill_level=excluded.skill_level-1;

-- name: SpendSP :one
UPDATE interlude_characters SET sp=sp-sqlc.arg(cost)::integer
WHERE owner_name=$1 AND object_id=$2 AND sp>=sqlc.arg(cost)::integer AND sqlc.arg(cost)::integer>=0
RETURNING xp,sp;

-- name: CharacterQuests :many
SELECT q.* FROM interlude_quests q JOIN interlude_characters c ON c.object_id=q.character_id
WHERE c.owner_name=$1 AND c.object_id=$2 ORDER BY q.quest_id;

-- name: BeginCharacterQuest :execrows
INSERT INTO interlude_quests(character_id,quest_id,stage)
SELECT c.object_id,sqlc.arg(quest_id)::integer,1 FROM interlude_characters c
WHERE c.owner_name=$1 AND c.object_id=$2
ON CONFLICT(character_id,quest_id) DO UPDATE SET stage=1 WHERE interlude_quests.stage=0;

-- name: AdvanceCharacterQuest :execrows
UPDATE interlude_quests q SET stage=sqlc.arg(next_stage)::integer
FROM interlude_characters c WHERE c.object_id=q.character_id AND c.owner_name=$1 AND c.object_id=$2
AND q.quest_id=$3 AND q.stage=sqlc.arg(previous_stage)::integer AND q.stage>0;

-- name: PromoteHumanMystic :execrows
UPDATE interlude_characters SET class_id=sqlc.arg(profession)::integer
WHERE sqlc.arg(profession)::integer IN (11,15) AND object_id=$1 AND owner_name=$2 AND class_id=10 AND xp>=sqlc.arg(min_xp)::bigint;

-- name: ConsumeMysticProof :execrows
DELETE FROM interlude_items i USING interlude_characters c
WHERE c.object_id=i.character_id AND c.object_id=$1 AND c.owner_name=$2
AND ((c.class_id=11 AND i.item_id=1292) OR (c.class_id=15 AND i.item_id=1201))
AND i.quantity=1 AND i.equipped_slot=-1;

-- name: LockBowItems :many
SELECT i.* FROM interlude_items i
JOIN interlude_characters c ON c.object_id=i.character_id
WHERE c.owner_name=$1 AND i.character_id=$2
AND (i.equipped_slot IN (7,8) OR i.object_id=$3)
ORDER BY i.object_id FOR UPDATE OF i;

-- name: PromoteFighter :execrows
UPDATE interlude_characters SET class_id=sqlc.arg(next_class)::integer
WHERE object_id=$1 AND owner_name=$2 AND class_id=sqlc.arg(previous_class)::integer
AND xp>=sqlc.arg(min_xp)::bigint;

-- name: ConsumeFighterProof :execrows
DELETE FROM interlude_items i USING interlude_characters c
WHERE c.object_id=i.character_id AND c.object_id=$1 AND c.owner_name=$2
AND i.item_id=$3 AND i.equipped_slot=-1;

-- name: LockFighterTraining :one
SELECT class_id FROM interlude_characters WHERE owner_name=$1 AND object_id=$2
AND xp>=sqlc.arg(min_xp)::bigint FOR UPDATE;

-- name: AwardInterludeBatch :many
UPDATE interlude_characters AS c
SET xp=c.xp+b.gain_xp, sp=c.sp+b.gain_sp
FROM jsonb_to_recordset(sqlc.arg(entries)::jsonb)
    AS b(object_id int, owner_name text, gain_xp bigint, gain_sp int)
WHERE c.object_id=b.object_id AND c.owner_name=b.owner_name
  AND b.gain_xp>=0 AND b.gain_sp>=0
RETURNING c.object_id,c.xp,c.sp;

-- name: ConsumeInterludePotions :execrows
UPDATE interlude_items AS i SET quantity=i.quantity-1
FROM interlude_characters AS c, jsonb_to_recordset(sqlc.arg(entries)::jsonb)
    AS b(character_id int, owner_name text, object_id int, quantity int)
WHERE c.object_id=b.character_id AND c.owner_name=b.owner_name
  AND i.character_id=c.object_id AND i.object_id=b.object_id AND i.item_id=1060
  AND i.quantity=b.quantity AND i.quantity>1;

-- name: FinishInterludePotions :execrows
DELETE FROM interlude_items AS i
USING interlude_characters AS c, jsonb_to_recordset(sqlc.arg(entries)::jsonb)
    AS b(character_id int, owner_name text, object_id int, quantity int)
WHERE c.object_id=b.character_id AND c.owner_name=b.owner_name
  AND i.character_id=c.object_id AND i.object_id=b.object_id AND i.item_id=1060
  AND i.quantity=b.quantity AND i.quantity=1;

-- name: LockQuestActor :one
SELECT class_id,xp,sp FROM interlude_characters
WHERE owner_name=$1 AND object_id=$2 FOR UPDATE;

-- name: LockKnightQuestItems :many
SELECT * FROM interlude_items WHERE character_id=$1
AND (item_id BETWEEN 1161 AND 1179 OR item_id=1271)
ORDER BY object_id FOR UPDATE;

-- name: LockDutyItems :many
SELECT * FROM interlude_items WHERE character_id=$1
AND (item_id BETWEEN 2633 AND 2646 OR item_id IN (3027,7562))
ORDER BY object_id FOR UPDATE;

-- name: LockTrialItems :many
SELECT * FROM interlude_items WHERE character_id=$1
AND (item_id BETWEEN 2734 AND 2761 OR item_id BETWEEN 2810 AND 2820 OR item_id IN (57,7562))
ORDER BY object_id FOR UPDATE;

-- name: LockFishingChampionship :one
SELECT standings FROM interlude_fishing_championship WHERE singleton FOR UPDATE;

-- name: SaveFishingChampionship :exec
UPDATE interlude_fishing_championship SET standings = $1 WHERE singleton;

-- name: SaveFishingPotion :execrows
INSERT INTO interlude_fishing_potion (character_id, skill_level, remaining_seconds)
SELECT c.object_id, sqlc.arg(skill_level)::int, sqlc.arg(remaining_seconds)::int
FROM interlude_characters c WHERE c.object_id=sqlc.arg(character_id) AND c.owner_name=sqlc.arg(owner_name)
ON CONFLICT (character_id) DO UPDATE SET skill_level=excluded.skill_level, remaining_seconds=excluded.remaining_seconds;

-- name: TakeFishingPotion :one
DELETE FROM interlude_fishing_potion p USING interlude_characters c
WHERE p.character_id=c.object_id AND c.object_id=sqlc.arg(character_id) AND c.owner_name=sqlc.arg(owner_name)
RETURNING p.skill_level,p.remaining_seconds;

-- name: FishingPotionAccess :one
SELECT (has_table_privilege('interlude_fishing_potion','SELECT')
 AND has_table_privilege('interlude_fishing_potion','INSERT')
 AND has_table_privilege('interlude_fishing_potion','DELETE')
 AND has_column_privilege('interlude_fishing_potion','skill_level','UPDATE')
 AND has_column_privilege('interlude_fishing_potion','remaining_seconds','UPDATE'))::boolean AS ready;

-- name: SaveSkillState :execrows
INSERT INTO interlude_skill_state (character_id, skills)
SELECT c.object_id, sqlc.arg(skills)::jsonb
FROM interlude_characters c WHERE c.object_id=sqlc.arg(character_id) AND c.owner_name=sqlc.arg(owner_name)
ON CONFLICT (character_id) DO UPDATE SET skills=excluded.skills;

-- name: TakeSkillState :one
DELETE FROM interlude_skill_state p USING interlude_characters c
WHERE p.character_id=c.object_id AND c.object_id=sqlc.arg(character_id) AND c.owner_name=sqlc.arg(owner_name)
RETURNING p.skills;

-- name: SkillStateAccess :one
SELECT (has_table_privilege('interlude_skill_state','SELECT')
 AND has_table_privilege('interlude_skill_state','INSERT')
 AND has_table_privilege('interlude_skill_state','DELETE')
 AND has_column_privilege('interlude_skill_state','skills','UPDATE'))::boolean AS ready;

-- name: RaidTimerAccess :one
SELECT has_table_privilege('interlude_raid_timers','SELECT')
   AND has_table_privilege('interlude_raid_timers','INSERT')
   AND has_table_privilege('interlude_raid_timers','UPDATE') AS allowed;

-- name: RaidDeadline :one
SELECT respawn_ms FROM interlude_raid_timers WHERE boss_id=$1;

-- name: CommitRaidDeath :execrows
INSERT INTO interlude_raid_timers (boss_id,respawn_ms)
VALUES ($1,$2)
ON CONFLICT (boss_id) DO UPDATE SET respawn_ms=excluded.respawn_ms
WHERE interlude_raid_timers.respawn_ms <= sqlc.arg(killed_ms)::bigint;

-- name: LockArmorItems :many
SELECT i.* FROM interlude_items i
JOIN interlude_characters c ON c.object_id=i.character_id
WHERE c.owner_name=$1 AND i.character_id=$2
AND (i.equipped_slot IN (10,11) OR i.object_id=$3)
ORDER BY i.object_id FOR UPDATE OF i;

-- name: PickInterludeAdenaBatch :many
INSERT INTO interlude_items(character_id,item_id,quantity)
SELECT c.object_id,57,b.amount
FROM jsonb_to_recordset(sqlc.arg(entries)::jsonb) AS b(object_id int,owner_name text,amount int)
JOIN interlude_characters c ON c.object_id=b.object_id AND c.owner_name=b.owner_name
WHERE b.amount>0
ORDER BY c.object_id
ON CONFLICT(character_id,item_id) WHERE item_id=57
DO UPDATE SET quantity=interlude_items.quantity+excluded.quantity
RETURNING *;

-- name: RequestWorld :execrows
WITH changed AS (
 UPDATE game_servers SET wanted=sqlc.arg(running),command_revision=command_revision+1
 WHERE id=sqlc.arg(server_id) AND chronicle='interlude' AND id BETWEEN 1 AND 255
 AND command_revision=sqlc.arg(expected)
 RETURNING name,wanted
)
INSERT INTO directory_events(actor,action,target)
SELECT sqlc.arg(actor)::text,CASE WHEN wanted THEN 'start' ELSE 'stop' END,name FROM changed;

-- name: BootstrapWorld :exec
UPDATE game_servers SET wanted=true,command_revision=1
WHERE id=$1 AND chronicle='interlude' AND command_revision=0;

-- name: WorldCommands :many
SELECT id,host(address)::text AS address,port,wanted,command_revision
FROM game_servers WHERE chronicle='interlude' AND id BETWEEN 1 AND 255 ORDER BY id;

-- name: ReportWorld :exec
UPDATE game_servers SET runtime_state=sqlc.arg(state),reported_at=clock_timestamp()
WHERE id=sqlc.arg(server_id) AND command_revision=sqlc.arg(expected)
 AND (runtime_state<>sqlc.arg(state) OR reported_at IS NULL OR reported_at<now()-interval '5 seconds');
