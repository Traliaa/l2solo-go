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

-- name: DirectoryCharacters :many
SELECT c.owner_name,c.object_id::bigint AS id,c.name,
 COALESCE((SELECT e.enabled FROM interlude_gm_events e
   WHERE e.character_id=c.object_id AND e.owner_name=c.owner_name
   ORDER BY e.revision DESC LIMIT 1),false)::boolean AS gm
FROM interlude_characters c WHERE c.owner_name=ANY(string_to_array(sqlc.arg(owners)::text,','))
ORDER BY c.owner_name,c.object_id;

-- name: CharacterGM :one
SELECT EXISTS (
 SELECT 1 FROM interlude_characters c JOIN public.player_accounts a ON a.username=c.owner_name
 WHERE c.object_id=$1 AND c.owner_name=$2 AND NOT a.disabled
 AND (SELECT e.enabled FROM interlude_gm_events e
      WHERE e.character_id=c.object_id AND e.owner_name=c.owner_name
      ORDER BY e.revision DESC LIMIT 1)
)::boolean AS allowed;

-- name: GMCharacters :many
SELECT c.object_id,c.name,c.owner_name,a.disabled,
 COALESCE(g.enabled,false)::boolean AS enabled,COALESCE(g.revision,0)::integer AS revision
FROM interlude_characters c JOIN public.player_accounts a ON a.username=c.owner_name
LEFT JOIN LATERAL (
 SELECT e.enabled,e.revision FROM interlude_gm_events e
 WHERE e.character_id=c.object_id AND e.owner_name=c.owner_name
 ORDER BY e.revision DESC LIMIT 1
) g ON true
WHERE c.object_id > sqlc.arg(cursor_id)::integer
 AND (sqlc.arg(account)::text='' OR c.owner_name=sqlc.arg(account)::text)
 AND (NOT sqlc.arg(only_gm)::boolean OR g.enabled)
 AND (strpos(lower(c.name),sqlc.arg(fragment)::text)>0 OR strpos(c.owner_name,sqlc.arg(fragment)::text)>0 OR c.object_id::text=sqlc.arg(fragment)::text)
ORDER BY c.object_id LIMIT 51;

-- name: ChangeCharacterGM :execrows
INSERT INTO interlude_gm_events(character_id,owner_name,character_name,revision,enabled,actor)
SELECT c.object_id,c.owner_name,c.name,sqlc.arg(expected)::integer+1,sqlc.arg(grant_gm)::boolean,sqlc.arg(actor)::text
FROM interlude_characters c JOIN public.player_accounts a ON a.username=c.owner_name
LEFT JOIN LATERAL (
 SELECT e.enabled,e.revision FROM interlude_gm_events e
 WHERE e.character_id=c.object_id AND e.owner_name=c.owner_name
 ORDER BY e.revision DESC LIMIT 1
) g ON true
WHERE c.object_id=sqlc.arg(character_id)::integer AND c.owner_name=sqlc.arg(owner_name)::text
 AND (NOT a.disabled OR NOT sqlc.arg(grant_gm)::boolean)
 AND COALESCE(g.revision,0)=sqlc.arg(expected)::integer
 AND COALESCE(g.enabled,false)<>sqlc.arg(grant_gm)::boolean
ON CONFLICT(character_id,owner_name,revision) DO NOTHING;

-- name: GMHistory :many
SELECT * FROM interlude_gm_events ORDER BY event_id DESC LIMIT 10;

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

-- name: CreateInterludeCharacter :one
WITH created AS (
 INSERT INTO interlude_characters (owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT DO NOTHING RETURNING object_id
), shortcuts AS (
 INSERT INTO interlude_shortcuts(character_id,class_slot,position_id,kind,target_id)
 SELECT c.object_id,0,s.position_id,s.kind,s.target_id FROM created c
 CROSS JOIN jsonb_to_recordset(sqlc.arg(starter_bar)::jsonb) s(position_id int,kind int,target_id int)
)
SELECT count(*) FROM created;

-- name: SaveInterludePosition :execrows
UPDATE interlude_characters SET pos_x=$1,pos_y=$2,pos_z=$3,heading=$4,
 qa_dion_leg=$7,qa_dion_until_ms=$8
WHERE object_id=$5 AND owner_name=$6;

-- name: BotSettings :one
SELECT revision, settings, credential, current_database()::text AS database_name,
       split_part(current_setting('server_version'), ' ', 1)::text AS server_version,
       (NOT pg_is_in_recovery() AND current_setting('transaction_read_only') = 'off'
         AND has_table_privilege('bot_profile','UPDATE'))::boolean AS can_update
FROM bot_profile WHERE server_id=$1;

-- name: HasInterludeServer :one
SELECT EXISTS (SELECT 1 FROM game_servers WHERE id=$1 AND chronicle='interlude') AS supported;

-- name: UpdateBotSettings :one
UPDATE bot_profile SET revision=revision+1,settings=$1,credential=$2,actor=$3,changed_at=now()
WHERE server_id=$5 AND revision=$4 RETURNING revision;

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

-- Q00255.ucMemo belongs to the tutorial script, not the visible journal.
-- name: ReadTutorialMemo :one
SELECT q.stage FROM interlude_quests q JOIN interlude_characters c ON c.object_id=q.character_id
WHERE c.object_id=$1 AND c.owner_name=$2 AND q.quest_id=255;

-- name: SetTutorialReminder :execrows
INSERT INTO interlude_quests(character_id,quest_id,stage)
SELECT c.object_id,255,3 FROM interlude_characters c JOIN interlude_tutorial t ON t.character_id=c.object_id
WHERE c.object_id=$1 AND c.owner_name=$2 AND t.stage=$3 AND t.stage IN (3,4)
ON CONFLICT(character_id,quest_id) DO UPDATE SET stage=3 WHERE interlude_quests.stage IN (3,4);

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
AND i.quantity>0 AND i.equipped_slot=-1;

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

-- name: SaveCharacterVitals :execrows
UPDATE interlude_characters SET current_mp=sqlc.arg(mana)::double precision,
 current_hp=sqlc.arg(health)::double precision, current_cp=sqlc.arg(cp)::double precision
WHERE owner_name=$1 AND object_id=$2;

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

-- name: FeedSinEaterExperience :execrows
UPDATE interlude_sin_eaters e SET xp=LEAST(e.xp+sqlc.arg(gain_xp)::bigint,sqlc.arg(max_xp)::bigint),
 sp=e.sp+sqlc.arg(gain_sp)::integer
FROM interlude_items i
WHERE e.control_id=i.object_id AND i.character_id=sqlc.arg(character_id)::integer
 AND i.object_id=sqlc.arg(control_id)::integer AND i.item_id=4425 AND i.quantity=1;

-- name: WorkshopBook :many
SELECT r.recipe_id FROM interlude_recipes r
JOIN interlude_characters c ON c.object_id=r.character_id
WHERE c.object_id=$1 AND c.owner_name=$2 AND c.class_id IN (57,118)
ORDER BY r.recipe_id;

-- name: LockWorkshopParticipants :many
SELECT object_id FROM interlude_characters
WHERE (object_id=sqlc.arg(buyer_id) AND owner_name=sqlc.arg(buyer_name))
   OR (object_id=sqlc.arg(seller_id) AND owner_name=sqlc.arg(seller_name) AND class_id IN (57,118))
ORDER BY object_id FOR UPDATE;

-- name: LockWorkshopRecipe :one
SELECT r.recipe_id FROM interlude_recipes r
JOIN interlude_training t ON t.character_id=r.character_id AND t.skill_id=172
WHERE r.character_id=$1 AND r.recipe_id=$2 AND t.skill_level >= sqlc.arg(min_rank)
FOR SHARE OF r,t;

-- name: LockDwarfStock :many
SELECT * FROM interlude_items WHERE character_id=$1 AND equipped_slot=-1
AND (item_id IN (57,1866,1868,3031,1661,7546,7547,1867,2916,3023,3024,3025,3030,3428,6622,7562,7607,7608,6500,6503,6507,6511,7621,7622,7623,7624,7625,7626,7627,7628)
 OR item_id BETWEEN 2784 AND 2809 OR item_id BETWEEN 2864 AND 2878
 OR item_id BETWEEN 3119 AND 3139 OR item_id BETWEEN 3238 AND 3275
 OR item_id BETWEEN 7063 AND 7066 OR item_id BETWEEN 7080 AND 7515)
ORDER BY object_id FOR UPDATE;

-- name: LockEnchantItems :many
SELECT i.* FROM interlude_items i
JOIN interlude_characters c ON c.object_id=i.character_id
WHERE c.object_id=sqlc.arg(actor_id) AND c.owner_name=sqlc.arg(owner_name)
 AND i.object_id IN (sqlc.arg(scroll_id),sqlc.arg(target_id))
ORDER BY i.object_id FOR UPDATE OF i;

-- name: SetEnchant :execrows
UPDATE interlude_items SET enchant_level=sqlc.arg(level),
 equipped_slot=CASE WHEN sqlc.arg(unequip)::boolean THEN -1 ELSE equipped_slot END
WHERE object_id=$1 AND character_id=$2 AND quantity=1;

-- name: BreakEnchantedItem :execrows
DELETE FROM interlude_items WHERE object_id=$1 AND character_id=$2 AND quantity=1;

-- name: ClassSlots :many
SELECT * FROM interlude_classes WHERE character_id=$1 ORDER BY slot;

-- name: SaveActiveClass :execrows
INSERT INTO interlude_classes(character_id,slot,active,class_id,xp,sp,training)
SELECT object_id,sqlc.arg(slot)::int,false,class_id,xp,sp,COALESCE(
 (SELECT jsonb_agg(jsonb_build_object('id',skill_id,'rank',skill_level) ORDER BY skill_id)
 FROM interlude_training WHERE character_id=c.object_id),'[]'::jsonb)
FROM interlude_characters c WHERE object_id=$1
ON CONFLICT(character_id,slot) DO UPDATE SET active=false,class_id=excluded.class_id,
 xp=excluded.xp,sp=excluded.sp,training=excluded.training WHERE interlude_classes.active;

-- name: NewSubclass :exec
INSERT INTO interlude_classes(character_id,slot,active,class_id,xp,sp,training)
VALUES ($1,$2,false,$3,$4,0,$5);

-- name: ClearClassTraining :exec
DELETE FROM interlude_training WHERE character_id=$1;

-- name: RestoreClassTraining :exec
INSERT INTO interlude_training(character_id,skill_id,skill_level)
SELECT character_id,t.id,t.rank FROM interlude_classes s
CROSS JOIN LATERAL jsonb_to_recordset(s.training) AS t(id integer,rank integer)
WHERE s.character_id=$1 AND s.slot=$2;

-- name: ActivateClass :execrows
WITH chosen AS (
 UPDATE interlude_classes AS x SET active=true WHERE x.character_id=$1 AND x.slot=$2 AND NOT active
 RETURNING character_id,class_id,xp,sp
)
UPDATE interlude_characters c SET class_id=s.class_id,xp=s.xp,sp=s.sp
FROM chosen s WHERE c.object_id=s.character_id;

-- name: LockDestinyStock :many
SELECT * FROM interlude_items WHERE character_id=$1 AND equipped_slot=-1
AND (item_id IN (57,1061,1831,79,97,171,175,210,234,268,287,2626,7883,7889,7893,7901,1460,5011,5904,5905)
 OR item_id BETWEEN 4287 AND 4295 OR item_id BETWEEN 4397 AND 4399 OR item_id BETWEEN 4665 AND 4673 OR item_id BETWEEN 6007 AND 6034
 OR item_id BETWEEN 6317 AND 6322 OR item_id BETWEEN 7587 AND 7599 OR item_id BETWEEN 7677 AND 7679)
ORDER BY object_id FOR UPDATE;

-- name: TakePipetteKnife :execrows
DELETE FROM interlude_items WHERE character_id=$1 AND equipped_slot=7 AND item_id=4665 AND quantity=1;

-- name: AccountBaseClasses :many
SELECT s.character_id,s.class_id FROM interlude_classes s
JOIN interlude_characters c ON c.object_id=s.character_id
WHERE c.owner_name=$1 AND s.slot=0 AND NOT s.active;

-- name: ClassStorageAccess :one
SELECT (has_table_privilege('interlude_classes','SELECT')
 AND has_table_privilege('interlude_classes','INSERT')
 AND has_table_privilege('interlude_classes','UPDATE')
 AND has_table_privilege('interlude_training','DELETE')
 AND has_column_privilege('interlude_characters','xp','UPDATE')
 AND has_column_privilege('interlude_characters','sp','UPDATE')
 AND has_column_privilege('interlude_characters','class_id','UPDATE'))::boolean AS ready;

-- name: MPCCRights :one
-- Clan skills are granted by current membership, never by character training.
SELECT COALESCE(c.rank, 0)::integer AS clan_level,
       COALESCE(c.leader = p.object_id, false)::boolean AS clan_leader,
       EXISTS (SELECT FROM interlude_items WHERE character_id=p.object_id AND item_id=8871 AND quantity>0 AND equipped_slot=-1) AS guide,
       EXISTS (SELECT FROM interlude_quests WHERE character_id=p.object_id AND quest_id=247 AND stage=-1) AS noble,
       COALESCE(c.imperium AND c.rank>=5 AND c.reputation>=0, false)::boolean AS imperium
FROM interlude_characters p
LEFT JOIN interlude_members m ON m.member=p.object_id
LEFT JOIN interlude_clans c ON c.leader=m.clan
WHERE p.object_id=$1 AND p.owner_name=$2;

-- name: LearnClanImperium :execrows
UPDATE interlude_clans c SET imperium=true
WHERE c.leader=$1 AND c.rank>=5 AND c.reputation>=0 AND NOT c.imperium
AND EXISTS (SELECT FROM interlude_members m WHERE m.member=c.leader AND m.clan=c.leader);

-- name: LiveClan :one
SELECT c.leader,c.name,c.rank,c.alliance,c.imperium,c.reputation,
 coalesce(ac.crest_id,0)::integer AS ally_crest_id
FROM interlude_clans c JOIN interlude_members m ON c.leader=m.clan
LEFT JOIN interlude_ally_crests ac ON ac.leader=c.alliance WHERE m.member=$1;
-- name: FoundClan :one
INSERT INTO interlude_clans(leader,name) VALUES($1,$2) ON CONFLICT DO NOTHING RETURNING leader;
-- name: LockClan :one
SELECT * FROM interlude_clans WHERE leader=$1 FOR UPDATE;
-- name: Enlist :one
INSERT INTO interlude_members(member,clan)
SELECT $1,$2 WHERE (SELECT count(*) FROM interlude_members WHERE clan=$2)<sqlc.arg(capacity)::integer
ON CONFLICT DO NOTHING RETURNING member;
-- name: LeaveClan :one
DELETE FROM interlude_members WHERE member=$1 AND member<>clan RETURNING member;
-- name: RaiseClan :one
UPDATE interlude_clans SET rank=rank+1 WHERE leader=$1 AND rank=$2 AND rank<5 RETURNING rank;
-- name: PayClanSP :one
UPDATE interlude_characters SET sp=sp-sqlc.arg(cost)::integer WHERE object_id=$1 AND sp>=sqlc.arg(cost)::integer RETURNING sp;
-- name: CastleStatus :one
SELECT * FROM interlude_castles WHERE castle=$1;
-- name: RegisterCastle :one
INSERT INTO interlude_attackers(castle,start_at,clan)
SELECT c.castle,c.start_at,k.leader FROM interlude_castles c JOIN interlude_clans k ON k.leader=$2
WHERE c.castle=$1 AND k.rank>=4 AND c.lord IS DISTINCT FROM k.leader AND c.start_at>now()+interval '24 hours'
AND NOT EXISTS(SELECT FROM interlude_castles WHERE lord=k.leader)
ON CONFLICT DO NOTHING RETURNING clan;
-- name: WithdrawCastle :one
DELETE FROM interlude_attackers a USING interlude_castles c WHERE a.castle=c.castle AND a.start_at=c.start_at AND c.start_at>now()+interval '24 hours' AND a.castle=$1 AND a.clan=$2 RETURNING a.clan;
-- name: SiegeClans :many
SELECT a.clan,a.defending,k.alliance FROM interlude_attackers a JOIN interlude_clans k ON k.leader=a.clan WHERE a.castle=$1 AND a.start_at=$2 AND NOT a.waiting;
-- name: ClanRoster :many
SELECT p.object_id,p.name,p.class_id,p.sex,p.xp,c.leader,c.name AS clan_name,c.rank,c.reputation,c.alliance,coalesce(a.name,'')::text AS ally_name,
 coalesce(ac.crest_id,0)::integer AS ally_crest_id
FROM interlude_members m JOIN interlude_characters p ON p.object_id=m.member
JOIN interlude_clans c ON c.leader=m.clan LEFT JOIN interlude_alliances a ON a.leader=c.alliance
LEFT JOIN interlude_ally_crests ac ON ac.leader=a.leader WHERE c.leader=$1
ORDER BY (p.object_id=c.leader) DESC,p.object_id;
-- name: EngraveGludio :one
UPDATE interlude_castles c SET lord=sqlc.arg(winner)::integer, fortifications='{}',mercenaries='[]',
 phase=CASE WHEN sqlc.arg(final_win)::boolean THEN 0 ELSE phase+1 END,
 start_at=CASE WHEN sqlc.arg(final_win)::boolean THEN c.start_at + interval '14 days' ELSE c.start_at END
WHERE c.castle=1 AND c.start_at=$1 AND c.phase=$2 AND c.lord IS DISTINCT FROM sqlc.arg(winner)::integer
AND now()>=c.start_at AND now()<c.start_at + interval '120 minutes'
AND EXISTS(SELECT FROM interlude_attackers a JOIN interlude_clans k ON k.leader=a.clan
 WHERE a.castle=c.castle AND a.start_at=c.start_at AND NOT a.waiting AND NOT a.defending AND k.rank>=4 AND k.leader=sqlc.arg(winner)::integer)
RETURNING castle;
-- name: FormerLordAttacks :exec
INSERT INTO interlude_attackers(castle,start_at,clan) VALUES(1,$1,$2)
ON CONFLICT(castle,start_at,clan) DO UPDATE SET defending=false;
-- name: SwitchGludio :exec
UPDATE interlude_attackers a SET defending=(a.clan=w.leader OR (w.alliance>0 AND w.alliance=m.alliance))
FROM interlude_clans m,interlude_clans w
WHERE NOT a.waiting AND a.castle=1 AND a.start_at=$1 AND a.clan=m.leader AND w.leader=$2;
-- name: FinishGludio :exec
UPDATE interlude_castles SET phase=0,mercenaries='[]',start_at=start_at+interval '14 days'
WHERE castle=1 AND start_at=$1 AND start_at+interval '120 minutes'<=now();

-- name: ApplyDefender :one
INSERT INTO interlude_attackers(castle,start_at,clan,waiting)
SELECT c.castle,c.start_at,k.leader,true FROM interlude_castles c JOIN interlude_clans k ON k.leader=$1
WHERE c.castle=1 AND c.lord<>k.leader AND k.rank>=4 AND c.start_at>now()+interval '24 hours'
AND NOT EXISTS(SELECT FROM interlude_castles WHERE lord=k.leader)
ON CONFLICT DO NOTHING RETURNING clan;
-- name: ApproveDefender :one
UPDATE interlude_attackers a SET waiting=false,defending=true
FROM interlude_castles c WHERE a.castle=1 AND c.castle=a.castle AND a.start_at=c.start_at
AND c.lord=$1 AND a.clan=$2 AND a.waiting AND c.start_at>now()+interval '24 hours' RETURNING a.clan;
-- name: RejectDefender :one
DELETE FROM interlude_attackers a USING interlude_castles c WHERE a.castle=1 AND c.castle=a.castle
AND a.start_at=c.start_at AND c.lord=$1 AND a.clan=$2 AND (a.waiting OR a.defending)
AND c.start_at>now()+interval '24 hours' RETURNING a.clan;

-- name: LockGludio :one
SELECT * FROM interlude_castles WHERE castle=1 AND lord=$1 AND start_at>clock_timestamp() FOR UPDATE;
-- name: SetGludioDefences :one
UPDATE interlude_castles SET fortifications=$1,mercenaries=$2
WHERE castle=1 AND lord=$3 AND start_at>clock_timestamp() RETURNING castle;

-- name: GludioSummoner :one
SELECT c.castle FROM interlude_castles c
JOIN interlude_attackers a ON (a.castle,a.start_at)=(c.castle,c.start_at)
JOIN interlude_members m ON a.clan=m.clan
WHERE c.castle=1 AND m.member=$1 AND c.start_at=$2 AND c.phase=$3
AND NOT a.waiting AND NOT a.defending AND c.lord IS DISTINCT FROM a.clan
AND c.start_at<=clock_timestamp() AND clock_timestamp()<c.start_at+interval '120 minutes'
AND NOT (c.seal_validation AND c.dawn AND EXISTS (SELECT FROM interlude_cabal s WHERE s.character_id=m.member AND s.side='dusk'))
FOR SHARE OF c,m;

-- name: ActivePet :one
SELECT * FROM interlude_profession_pets WHERE character_id=$1 AND owner_name=$2 AND active;

-- name: CallPet :one
INSERT INTO interlude_profession_pets(control_id,character_id,item_id,xp,hp,mp,fed,owner_name,active,before_xp,until_ms,x,y,z)
SELECT i.object_id,i.character_id,i.item_id,$1,$2,$3,$4,c.owner_name,true,0,0,0,0,0
FROM interlude_items i JOIN interlude_characters c ON c.object_id=i.character_id
WHERE i.object_id=$5 AND i.character_id=$6 AND i.item_id=$7 AND c.owner_name=$8
 AND i.quantity=1 AND i.equipped_slot=-1
ON CONFLICT(control_id) DO UPDATE SET active=true
WHERE interlude_profession_pets.owner_name=excluded.owner_name AND NOT interlude_profession_pets.active AND interlude_profession_pets.character_id=excluded.character_id
AND interlude_profession_pets.item_id=excluded.item_id
RETURNING *;

-- name: StorePetHealth :execrows
UPDATE interlude_profession_pets SET mp=sqlc.arg(mana)::integer,hp=$1,until_ms=$2,x=$3,y=$4,z=$5,active=$6,
before_xp=CASE WHEN $1=0 THEN xp ELSE 0 END,
xp=CASE WHEN $1=0 THEN xp-sqlc.arg(loss)::integer WHEN before_xp>0 THEN before_xp ELSE xp END
WHERE control_id=sqlc.arg(control_id) AND interlude_profession_pets.character_id=sqlc.arg(character_id) AND active
AND mp=sqlc.arg(previous_mp)::integer AND hp=sqlc.arg(previous_hp) AND until_ms=sqlc.arg(previous_until)
AND EXISTS (SELECT FROM interlude_items i WHERE i.object_id=control_id AND i.character_id=interlude_profession_pets.character_id AND i.item_id=interlude_profession_pets.item_id);

-- name: DecayPet :one
WITH expired AS (
 DELETE FROM interlude_items i USING interlude_profession_pets p
 WHERE i.object_id=p.control_id AND i.character_id=p.character_id AND i.item_id=p.item_id
AND p.control_id=$1 AND p.character_id=$2 AND p.active AND p.hp=0 AND p.until_ms<=$3
 RETURNING i.character_id,i.object_id
), returned AS (
 INSERT INTO interlude_items(character_id,object_id,item_id,quantity) OVERRIDING SYSTEM VALUE
 SELECT e.character_id,g.object_id,g.item_id,g.quantity FROM expired e
 JOIN interlude_profession_pet_items g ON g.control_id=e.object_id
)
SELECT count(*)::bigint FROM expired;

-- name: ExpiredPetControls :many
SELECT owner_name,character_id,control_id FROM interlude_profession_pets
WHERE active AND hp=0 AND until_ms<=$1 ORDER BY until_ms;

-- name: PetStorageAccess :one
SELECT (has_table_privilege('interlude_profession_pet_items','SELECT')
 AND has_table_privilege('interlude_profession_pet_items','INSERT')
 AND has_column_privilege('interlude_profession_pet_items','slot','UPDATE')
 AND has_table_privilege('interlude_profession_pet_items','DELETE')
 AND has_table_privilege('interlude_profession_pets','SELECT')
 AND has_table_privilege('interlude_profession_pets','INSERT')
 AND has_table_privilege('interlude_profession_pets','UPDATE')
 AND has_table_privilege('interlude_items','INSERT')
 AND has_table_privilege('interlude_items','DELETE'))::boolean;

-- name: PetGear :many
SELECT * FROM interlude_profession_pet_items WHERE control_id=$1 ORDER BY object_id;

-- name: LockPetGear :one
SELECT control_id FROM interlude_profession_pets
WHERE control_id=$1 AND character_id=$2 AND active AND hp>0 FOR UPDATE;

-- name: GivePetGear :execrows
WITH moved AS (
 DELETE FROM interlude_items WHERE character_id=$1 AND interlude_items.object_id=$2 AND interlude_items.item_id=$3
 AND equipped_slot=-1 AND quantity=1 AND enchant_level=0 RETURNING object_id,item_id
)
INSERT INTO interlude_profession_pet_items(control_id,object_id,item_id,quantity)
SELECT $4,object_id,item_id,1 FROM moved;

-- name: TakePetGear :execrows
WITH moved AS (
 DELETE FROM interlude_profession_pet_items WHERE control_id=$1 AND interlude_profession_pet_items.object_id=$2 AND interlude_profession_pet_items.quantity=1 RETURNING object_id,item_id
)
INSERT INTO interlude_items(character_id,object_id,item_id,quantity) OVERRIDING SYSTEM VALUE
SELECT $3,object_id,item_id,1 FROM moved;

-- name: UnequipPet :exec
UPDATE interlude_profession_pet_items SET slot=-1 WHERE control_id=$1 AND slot=$2;

-- name: EquipPet :execrows
UPDATE interlude_profession_pet_items SET slot=$1 WHERE control_id=$2 AND object_id=$3 AND slot=-1;

-- name: ChangeSummonRank :execrows
UPDATE interlude_training SET skill_level=$1
WHERE character_id=$2 AND skill_id=$3 AND skill_level=sqlc.arg(previous)::integer;

-- name: PaySummonEnchant :one
UPDATE interlude_characters SET xp=xp-sqlc.arg(experience)::bigint,sp=sp-sqlc.arg(cost)::integer
WHERE object_id=$1 AND owner_name=$2 AND class_id=$3 AND xp=sqlc.arg(before_xp)::bigint
AND sp>=sqlc.arg(required_sp)::integer AND xp-sqlc.arg(experience)>=sqlc.arg(level_floor)::bigint RETURNING xp,sp;

-- name: StageSoloPickup :execrows
WITH expired AS (
 SELECT j.token FROM public.solo_pickups j
 WHERE j.world_name=current_schema() AND j.delivered_at<statement_timestamp()-interval '24 hours'
 ORDER BY j.delivered_at LIMIT 4 FOR UPDATE SKIP LOCKED
), trimmed AS (
 DELETE FROM public.solo_pickups j USING expired e WHERE j.token=e.token
)
INSERT INTO public.solo_pickups(token,owner_name,character_id,item_id,amount,stack_id)
SELECT sqlc.arg(token)::text,sqlc.arg(owner_name)::text,sqlc.arg(character_id)::integer,sqlc.arg(item_id)::integer,sqlc.arg(amount)::integer,sqlc.arg(stack_id)::integer
FROM interlude_characters c JOIN interlude_bags b ON b.character_id=c.object_id
WHERE c.object_id=sqlc.arg(character_id) AND c.owner_name=sqlc.arg(owner_name) AND sqlc.arg(amount)>0 AND sqlc.arg(item_id)>0
 AND (sqlc.arg(stack_id)=0 OR EXISTS (SELECT FROM interlude_items i WHERE i.character_id=sqlc.arg(character_id) AND i.item_id=sqlc.arg(item_id)
   AND i.object_id=sqlc.arg(stack_id) AND i.quantity::bigint+sqlc.arg(amount)<=2147483647))
 AND (sqlc.arg(item_id)<>57 OR NOT EXISTS (SELECT FROM interlude_items i WHERE i.character_id=sqlc.arg(character_id) AND i.item_id=57
   AND i.quantity::bigint+sqlc.arg(amount)>2147483647))
ON CONFLICT(token) DO NOTHING;

-- name: SoloPickup :one
SELECT character_id,item_id,amount,stack_id,result FROM public.solo_pickups
WHERE token=$1 AND world_name=current_schema() AND owner_name=$2 FOR UPDATE;

-- name: FinishSoloPickup :execrows
UPDATE public.solo_pickups SET result=$2,delivered_at=clock_timestamp()
WHERE token=$1 AND world_name=current_schema() AND delivered_at IS NULL;

-- name: NextSoloPickup :one
SELECT token FROM public.solo_pickups
WHERE world_name=current_schema() AND owner_name=$1 AND delivered_at IS NULL
ORDER BY created_at,token LIMIT 1;

-- name: SaveVisibleLoot :execrows
WITH expired AS (
 SELECT token FROM public.visible_loot WHERE world_name=current_schema() AND expires_at<=now()
 ORDER BY expires_at LIMIT 256
), trimmed AS (
 DELETE FROM public.visible_loot WHERE world_name=current_schema() AND token IN (SELECT token FROM expired)
)
INSERT INTO public.visible_loot(token,item_id,amount,payload,expires_at)
SELECT d->>'Token',(d->>'Item')::integer,(d->>'Count')::integer,d,(d->>'Expires')::timestamptz
FROM jsonb_array_elements($1::jsonb) d ON CONFLICT DO NOTHING;

-- name: LoadVisibleLoot :many
SELECT payload FROM public.visible_loot WHERE world_name=current_schema() AND expires_at>now() ORDER BY token;

-- name: ConsumeVisibleLoot :execrows
DELETE FROM public.visible_loot WHERE world_name=current_schema() AND token=$1 AND item_id=$2 AND amount=$3;

-- name: SaveSpoilCorpses :execrows
WITH expired AS (
 SELECT token FROM public.spoil_corpses WHERE world_name=current_schema() AND expires_at<=now()
 ORDER BY expires_at LIMIT 1024 FOR UPDATE SKIP LOCKED
), trimmed AS (
 DELETE FROM public.spoil_corpses WHERE world_name=current_schema() AND token IN (SELECT token FROM expired)
)
INSERT INTO public.spoil_corpses(token,payload,expires_at)
SELECT d->>'Token',d,(d->>'Expires')::timestamptz
FROM jsonb_array_elements($1::jsonb) d ON CONFLICT DO NOTHING;

-- name: LoadSpoilCorpses :many
SELECT token,payload,swept,consumed FROM public.spoil_corpses WHERE world_name=current_schema() AND expires_at>now();

-- name: TakeSpoil :execrows
UPDATE public.spoil_corpses SET swept=true
WHERE world_name=current_schema() AND token=$1 AND NOT swept AND NOT consumed AND expires_at>clock_timestamp();

-- name: ConsumeSpoilBody :execrows
UPDATE public.spoil_corpses SET consumed=true
WHERE world_name=current_schema() AND token=$1 AND NOT consumed AND expires_at>clock_timestamp();

-- name: ObserverServers :many
SELECT id,name,port,
 CASE WHEN reported_at IS NULL THEN online ELSE (runtime_state='online' AND reported_at>now()-interval '15 seconds') END::boolean AS online
FROM game_servers WHERE chronicle='interlude' AND id BETWEEN 1 AND 255 ORDER BY id;

-- name: HF5Counts :many
SELECT kind, count(*) AS total FROM hf5_catalog.entries GROUP BY kind
UNION ALL SELECT 'raids'::text, count(*) FROM hf5_catalog.entries
WHERE kind='npcs' AND subtype IN ('L2RaidBoss','L2GrandBoss');

-- name: HF5Page :many
SELECT code, name, subtype, count(*) OVER () AS total
FROM hf5_catalog.entries
WHERE kind=sqlc.arg(section)::text
 AND (NOT sqlc.arg(raids)::boolean OR subtype IN ('L2RaidBoss','L2GrandBoss'))
 AND (sqlc.arg(term)::text='' OR code::text=sqlc.arg(term) OR strpos(lower(name),lower(sqlc.arg(term)))>0)
ORDER BY (code::text=sqlc.arg(term)) DESC, code
LIMIT 30 OFFSET sqlc.arg(skip_rows)::int;

-- name: HF5Entry :one
SELECT code, name, subtype, source, properties, definition
FROM hf5_catalog.entries
WHERE kind=sqlc.arg(section)::text AND code=sqlc.arg(id)::int
 AND (NOT sqlc.arg(raids)::boolean OR subtype IN ('L2RaidBoss','L2GrandBoss'));

-- name: PortalPlayer :one
SELECT username FROM public.player_identities WHERE subject=$1;

-- name: LinkPortalPlayer :execrows
INSERT INTO public.player_identities(subject,username) VALUES ($1,$2)
ON CONFLICT DO NOTHING;
-- name: ProfessionStorageAccess :one
SELECT (has_table_privilege('interlude_profession_vars','SELECT')
 AND has_table_privilege('interlude_profession_vars','INSERT')
 AND has_column_privilege('interlude_profession_vars','data','UPDATE')
 AND has_table_privilege('interlude_profession_pet_skills','SELECT')
 AND has_table_privilege('interlude_profession_pet_skills','INSERT')
 AND has_table_privilege('interlude_profession_pet_skills','DELETE')
 AND has_column_privilege('interlude_profession_pet_skills','skill_rank','UPDATE')
 AND has_column_privilege('interlude_profession_pet_skills','paused_ms','UPDATE')
 AND has_column_privilege('interlude_profession_pet_skills','until_ms','UPDATE')
 AND has_column_privilege('interlude_profession_pet_items','quantity','UPDATE')
 AND has_column_privilege('interlude_characters','class_id','UPDATE'))::boolean AS ready;

-- name: ListShortcuts :many
SELECT s.position_id,s.kind,s.target_id FROM interlude_shortcuts s
 JOIN interlude_characters c ON c.object_id=s.character_id
 WHERE s.character_id=$1 AND c.owner_name=$2 AND s.class_slot=$3 ORDER BY s.position_id;

-- name: SetShortcut :execrows
INSERT INTO interlude_shortcuts(character_id,class_slot,position_id,kind,target_id)
 SELECT c.object_id,sqlc.arg(class_slot)::integer,sqlc.arg(position_id)::integer,sqlc.arg(kind)::integer,sqlc.arg(target_id)::integer
 FROM interlude_characters c WHERE c.object_id=sqlc.arg(character_id) AND c.owner_name=sqlc.arg(owner_name)
 ON CONFLICT(character_id,class_slot,position_id) DO UPDATE SET kind=excluded.kind,target_id=excluded.target_id;

-- name: DeleteShortcut :exec
DELETE FROM interlude_shortcuts s USING interlude_characters c
 WHERE s.character_id=c.object_id AND s.character_id=$1 AND c.owner_name=$2 AND s.class_slot=$3 AND s.position_id=$4;

-- name: LockMarketBag :many
SELECT * FROM interlude_items WHERE character_id=$1 ORDER BY object_id FOR UPDATE;

-- name: ClearItemBindings :exec
DELETE FROM interlude_shortcuts WHERE character_id=$1 AND kind=1 AND target_id=$2;

-- name: MarketPetControl :one
SELECT EXISTS (
 SELECT control_id FROM interlude_profession_pets WHERE control_id=sqlc.arg(object_id)::integer
 UNION ALL SELECT control_id FROM interlude_dragons WHERE control_id=sqlc.arg(object_id)::integer
 UNION ALL SELECT control_id FROM interlude_sin_eaters WHERE control_id=sqlc.arg(object_id)::integer
)::boolean;
-- name: RecordBotPrice :exec
INSERT INTO public.bot_market_prices(actor,kind,product,unit_price,quantity,rate)
VALUES($1,$2,$3,$4,$5,$6);

-- name: RecordBotFight :execrows
INSERT INTO public.bot_olympiad(fight_day,winner,loser,winner_class,loser_class)
VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING;

-- name: BotFights :many
SELECT * FROM public.bot_olympiad WHERE fight_day/100=$1::integer;

-- name: BotMarketRates :many
SELECT DISTINCT ON (product) product,rate FROM public.bot_market_prices
WHERE actor=$1 AND kind='rate' ORDER BY product,event_id DESC;

-- name: LockMarketPair :many
SELECT object_id FROM interlude_characters
WHERE (object_id=sqlc.arg(customer_id) AND owner_name=sqlc.arg(customer_name))
 OR (object_id=sqlc.arg(merchant_id) AND owner_name=sqlc.arg(merchant_name))
ORDER BY object_id FOR UPDATE;

-- name: GMSetXP :one
UPDATE interlude_characters SET xp=sqlc.arg(new_xp)::bigint
WHERE owner_name=$1 AND object_id=$2 AND class_id=$3 AND xp=sqlc.arg(expected_xp)::bigint
RETURNING xp,sp;

-- name: GMTeach :execrows
INSERT INTO interlude_training(character_id,skill_id,skill_level)
SELECT object_id,sqlc.arg(skill)::integer,sqlc.arg(rank)::integer FROM interlude_characters
WHERE owner_name=$1 AND object_id=$2 AND class_id=$3
ON CONFLICT(character_id,skill_id) DO UPDATE SET skill_level=excluded.skill_level
WHERE interlude_training.skill_level<excluded.skill_level;

-- name: StartErrand :exec
INSERT INTO public.bot_errands(actor,field_x,field_y,field_z,vendor,shop,heading_back)
VALUES($1,$2,$3,$4,$5,$6,false);

-- name: ReturningErrand :execrows
UPDATE public.bot_errands SET heading_back=true WHERE actor=$1 AND NOT heading_back;

-- name: FinishErrand :exec
DELETE FROM public.bot_errands WHERE actor=$1;

-- name: ActiveErrands :many
SELECT * FROM public.bot_errands WHERE actor=ANY(string_to_array(sqlc.arg(actors)::text,',')::integer[]);

-- name: LockBotAid :one
SELECT statement_timestamp()::timestamptz AS checked_at
FROM public.interlude_characters h JOIN public.interlude_characters b ON b.object_id=sqlc.arg(witness)
WHERE h.object_id=sqlc.arg(helper) AND h.owner_name=sqlc.arg(player_owner)
  AND b.owner_name=sqlc.arg(bot_owner) AND h.owner_name<>b.owner_name
FOR NO KEY UPDATE OF h;

-- name: LoadBotAid :many
SELECT m.* FROM public.bot_aid_memory m
JOIN public.interlude_characters h ON h.object_id=m.helper
WHERE m.world=1 AND m.helper=sqlc.arg(helper) AND h.owner_name=sqlc.arg(player_owner)
  AND m.helped_at<=sqlc.arg(as_of)::timestamptz
  AND m.helped_at>sqlc.arg(as_of)::timestamptz-interval '2160 hours'
ORDER BY m.helped_at DESC, m.witness LIMIT 32;

-- name: SaveBotAid :execrows
INSERT INTO public.bot_aid_memory(world,helper,witness,trust,aids,helped_at,cast_ns)
VALUES (1,$1,$2,$3,$4,$5,$6)
ON CONFLICT(world,helper,witness) DO UPDATE SET
trust=excluded.trust, aids=excluded.aids, helped_at=excluded.helped_at, cast_ns=excluded.cast_ns
WHERE bot_aid_memory.cast_ns<excluded.cast_ns
  AND bot_aid_memory.helped_at<=excluded.helped_at-interval '90 seconds';

-- name: TrimBotAid :exec
DELETE FROM public.bot_aid_memory m
WHERE m.world=1 AND m.helper=sqlc.arg(helper)
AND (m.helped_at<=sqlc.arg(as_of)::timestamptz-interval '2160 hours'
 OR m.witness IN (SELECT a.witness FROM public.bot_aid_memory a WHERE a.world=1 AND a.helper=sqlc.arg(helper)
 ORDER BY a.helped_at DESC, a.witness OFFSET 32));

-- name: FoundAlliance :one
INSERT INTO interlude_alliances(leader,name)
SELECT c.leader,sqlc.arg(name)::text FROM interlude_clans c
JOIN interlude_members m ON m.member=c.leader AND m.clan=c.leader
WHERE c.leader=$1 AND c.rank>=5 AND c.alliance=0
AND NOT EXISTS(SELECT FROM interlude_clans x WHERE x.alliance=c.leader)
ON CONFLICT DO NOTHING RETURNING leader;

-- name: AllyOffer :one
SELECT a.name FROM interlude_alliances a
JOIN interlude_clans c ON c.leader=a.leader AND c.alliance=a.leader
JOIN interlude_clans guest ON guest.leader=sqlc.arg(guest) AND guest.alliance=0
WHERE a.leader=sqlc.arg(leader) AND c.rank>=5
AND (SELECT count(*) FROM interlude_clans x WHERE x.alliance=a.leader)<3;

-- name: JoinAlliance :one
UPDATE interlude_clans c SET alliance=sqlc.arg(ally)::integer
WHERE c.leader=sqlc.arg(guest) AND c.alliance=0
AND EXISTS(SELECT FROM interlude_alliances a JOIN interlude_members m ON m.member=a.leader AND m.clan=a.leader
 WHERE a.leader=sqlc.arg(ally))
AND EXISTS(SELECT FROM interlude_members m WHERE m.member=c.leader AND m.clan=c.leader)
AND (SELECT count(*) FROM interlude_clans x WHERE x.alliance=sqlc.arg(ally))<3
RETURNING c.leader;

-- name: AllianceMembers :many
SELECT a.name AS ally_name,a.leader AS ally,c.leader,c.rank,c.name AS clan_name,p.name AS leader_name,m.member
FROM interlude_members self
JOIN interlude_clans own ON own.leader=self.clan
JOIN interlude_alliances a ON a.leader=own.alliance
JOIN interlude_clans c ON c.alliance=a.leader
JOIN interlude_characters p ON p.object_id=c.leader
JOIN interlude_members m ON m.clan=c.leader
WHERE self.member=$1
ORDER BY (c.leader=a.leader) DESC,c.leader,m.member;

-- name: ActiveAllyPenalty :one
SELECT kind FROM interlude_ally_penalties WHERE clan=$1 AND expires_at>statement_timestamp();

-- name: SaveAllyPenalty :exec
INSERT INTO interlude_ally_penalties(clan,kind,expires_at) VALUES($1,$2,$3)
ON CONFLICT(clan) DO UPDATE SET kind=excluded.kind, expires_at=excluded.expires_at;

-- name: ClearAllyPenalty :exec
DELETE FROM interlude_ally_penalties WHERE clan=$1;

-- name: AllianceClanByName :one
SELECT leader FROM interlude_clans WHERE lower(name)=lower(sqlc.arg(name)::text);

-- name: DetachAllyClans :many
UPDATE interlude_clans c SET alliance=0
WHERE c.alliance=sqlc.arg(root)::integer
 AND (sqlc.arg(target)::integer=0 OR c.leader=sqlc.arg(target))
 AND EXISTS (SELECT FROM interlude_alliances a WHERE a.leader=sqlc.arg(root))
 AND EXISTS (SELECT FROM interlude_members m WHERE m.member=sqlc.arg(actor)::integer AND m.clan=m.member)
RETURNING c.leader;

-- name: RemoveAlliance :one
DELETE FROM interlude_alliances WHERE leader=$1 RETURNING leader;

-- name: AllianceCrest :one
SELECT image FROM interlude_ally_crests WHERE crest_id=$1;

-- name: SaveAllianceCrest :one
INSERT INTO interlude_ally_crests(leader,image)
SELECT a.leader,sqlc.arg(image)::bytea FROM interlude_alliances a WHERE a.leader=sqlc.arg(leader)
ON CONFLICT(leader) DO UPDATE SET crest_id=excluded.crest_id,image=excluded.image
RETURNING crest_id;

-- name: DeleteAllianceCrest :exec
DELETE FROM interlude_ally_crests WHERE leader=$1;

-- name: ReadMacros :one
SELECT m.next_id,m.entries FROM interlude_macros m JOIN interlude_characters c ON c.object_id=m.character_id
 WHERE m.character_id=$1 AND c.owner_name=$2;

-- name: SaveMacros :execrows
INSERT INTO interlude_macros(character_id,next_id,entries)
 SELECT c.object_id,sqlc.arg(next_id)::integer,sqlc.arg(entries)::jsonb FROM interlude_characters c
 WHERE c.object_id=sqlc.arg(character_id) AND c.owner_name=sqlc.arg(owner_name)
 ON CONFLICT(character_id) DO UPDATE SET next_id=excluded.next_id,entries=excluded.entries;

-- name: DeleteMacroShortcuts :exec
DELETE FROM interlude_shortcuts s USING interlude_characters c
 WHERE s.character_id=c.object_id AND s.character_id=$1 AND c.owner_name=$2 AND s.kind=4 AND s.target_id=$3;

-- name: ShadowWeapon :one
SELECT * FROM interlude_shadow_weapons WHERE object_id=$1;

-- name: SetShadowMinutes :execrows
UPDATE interlude_shadow_weapons w SET minutes=sqlc.arg(minutes),tick_ms=sqlc.arg(tick_ms)
FROM interlude_items i JOIN interlude_characters c ON c.object_id=i.character_id
WHERE w.object_id=sqlc.arg(object_id) AND i.object_id=w.object_id AND c.object_id=sqlc.arg(character_id)
AND c.owner_name=sqlc.arg(owner_name) AND w.minutes=sqlc.arg(previous)::int;

-- name: ExpireShadowWeapon :execrows
DELETE FROM interlude_items i USING interlude_characters c, interlude_shadow_weapons w
WHERE i.object_id=sqlc.arg(object_id) AND w.object_id=i.object_id AND w.minutes=sqlc.arg(previous)::int
AND i.character_id=sqlc.arg(character_id) AND c.object_id=i.character_id AND c.owner_name=sqlc.arg(owner_name);
