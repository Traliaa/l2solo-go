#!/bin/bash
# New dedicated Debian LXC. Install the supplied standalone Go binary.
set -euo pipefail
test "$(id -u)" = 0
binary=${1:?path to linux binary}
test -s "$binary"
test ! -e /etc/solo.env
: "${OIDC_ISSUER:?required}" "${OIDC_ADMIN_SUBJECTS:?required}"
[[ $OIDC_ISSUER =~ ^https://[a-zA-Z0-9./:_-]+$ && $OIDC_ADMIN_SUBJECTS =~ ^[a-zA-Z0-9,-]+$ ]]
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y --no-install-recommends postgresql curl ca-certificates
systemctl enable --now postgresql
useradd --system --no-create-home --shell /usr/sbin/nologin soloapp
useradd --system --no-create-home --shell /usr/sbin/nologin sologin
useradd --system --no-create-home --shell /usr/sbin/nologin solomigrate
install -m 755 "$binary" /usr/local/bin/l2solo
cd /
runuser -u postgres -- psql -v ON_ERROR_STOP=1 <<'SQL'
CREATE ROLE solomigrate LOGIN;
CREATE ROLE soloapp LOGIN;
CREATE ROLE sologin LOGIN;
CREATE DATABASE solo OWNER solomigrate;
REVOKE ALL ON DATABASE solo FROM PUBLIC;
GRANT CONNECT ON DATABASE solo TO soloapp, sologin;
SQL
dsn='host=/var/run/postgresql dbname=solo sslmode=disable'
runuser -u solomigrate -- env DATABASE_URL="$dsn user=solomigrate" /usr/local/bin/l2solo migrate
runuser -u solomigrate -- psql -d solo -v ON_ERROR_STOP=1 <<'SQL'
GRANT USAGE ON SCHEMA public TO soloapp, sologin;
GRANT SELECT, UPDATE ON settings TO soloapp;
GRANT SELECT, INSERT ON changes TO soloapp;
GRANT SELECT, INSERT ON player_accounts, game_servers TO sologin;
GRANT UPDATE(attempts,window_start) ON player_accounts TO sologin;
GRANT SELECT(username, disabled, revision), INSERT(username, password_hash), UPDATE(disabled, revision) ON player_accounts TO soloapp;
GRANT SELECT, INSERT(id, name, address, port, chronicle) ON game_servers TO soloapp;
GRANT UPDATE(wanted,command_revision) ON game_servers TO soloapp;
GRANT UPDATE(wanted,command_revision,runtime_state,reported_at) ON game_servers TO sologin;
GRANT SELECT, UPDATE ON bot_profile TO soloapp;
GRANT SELECT(server_id,singleton,revision,settings) ON bot_profile TO sologin;
GRANT SELECT, INSERT, UPDATE, DELETE ON interlude_characters, interlude_bags,
 interlude_items, interlude_tutorial, interlude_training, interlude_quests,
 interlude_recipes, interlude_fishing_championship, interlude_fishing_potion,
 interlude_skill_state, interlude_raid_timers TO sologin;
GRANT SELECT, INSERT, UPDATE(quantity), DELETE ON interlude_warehouse_items TO sologin;
GRANT USAGE ON SEQUENCE interlude_items_object_id_seq TO sologin;
GRANT SELECT ON directory_events TO soloapp;
GRANT SELECT, INSERT, UPDATE(xp) ON interlude_dragons TO sologin;
GRANT SELECT, INSERT, UPDATE(control_id), DELETE ON interlude_adventure TO sologin;
GRANT SELECT, INSERT, UPDATE(xp,sp) ON interlude_sin_eaters TO sologin;
GRANT SELECT(character_id,owner_name,enabled,revision) ON interlude_gm_events TO sologin;
GRANT SELECT(object_id,owner_name,name) ON interlude_characters TO soloapp;
GRANT SELECT, INSERT(character_id,owner_name,character_name,revision,enabled,actor) ON interlude_gm_events TO soloapp;
GRANT SELECT, INSERT, UPDATE ON interlude_classes, interlude_profession_pets TO sologin;
GRANT SELECT, INSERT, UPDATE(rank,alliance,imperium) ON interlude_clans TO sologin;
GRANT SELECT, INSERT, DELETE ON interlude_members TO sologin;
GRANT SELECT, INSERT, DELETE ON interlude_alliances TO sologin;
GRANT SELECT, INSERT, UPDATE, DELETE ON interlude_ally_penalties TO sologin;
GRANT SELECT, INSERT, UPDATE, DELETE ON interlude_ally_crests TO sologin;
GRANT USAGE ON SEQUENCE interlude_ally_crests_crest_id_seq TO sologin;
GRANT SELECT, UPDATE(lord,phase,fortifications,mercenaries,start_at) ON interlude_castles TO sologin;
GRANT SELECT, INSERT, UPDATE(defending,waiting), DELETE ON interlude_attackers TO sologin;
GRANT SELECT ON interlude_cabal TO sologin;
GRANT SELECT, INSERT, UPDATE(slot,quantity), DELETE ON interlude_profession_pet_items TO sologin;
GRANT SELECT, INSERT, UPDATE(data) ON interlude_profession_vars TO sologin;
GRANT SELECT, INSERT, UPDATE(skill_rank,paused_ms,until_ms), DELETE ON interlude_profession_pet_skills TO sologin;
GRANT INSERT ON directory_events TO soloapp, sologin;
GRANT SELECT, UPDATE(hp,revision,available_at) ON creatures TO sologin;
GRANT SELECT, INSERT, UPDATE(x,y,hp,xp,shards) ON avatars TO sologin;
GRANT SELECT, INSERT, UPDATE, DELETE ON player_sessions TO sologin;
SQL
(
umask 077
set -C
printf 'DATABASE_URL="%s user=soloapp"\nLISTEN=127.0.0.1:8088\nOIDC_ISSUER=%s\nOIDC_ADMIN_SUBJECTS=%s\n' "$dsn" "$OIDC_ISSUER" "$OIDC_ADMIN_SUBJECTS" > /etc/solo.env
)
cat >/etc/systemd/system/l2solo.service <<'UNIT'
[Unit]
Description=Solo server console
After=postgresql.service network.target
Wants=postgresql.service
[Service]
User=soloapp
EnvironmentFile=/etc/solo.env
ExecStart=/usr/local/bin/l2solo all
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes
UMask=0077
[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now l2solo
curl --retry 8 --retry-connrefused --retry-delay 1 -fsS http://127.0.0.1:8088/readyz
