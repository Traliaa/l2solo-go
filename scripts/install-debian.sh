#!/bin/bash
# New dedicated Debian LXC. Install the supplied standalone Go binary.
set -euo pipefail
test "$(id -u)" = 0
binary=${1:?path to linux binary}
test -s "$binary"
test ! -e /etc/solo.env
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y --no-install-recommends postgresql curl openssl
systemctl enable --now postgresql
useradd --system --no-create-home --shell /usr/sbin/nologin soloapp
useradd --system --no-create-home --shell /usr/sbin/nologin solomigrate
install -m 755 "$binary" /usr/local/bin/l2solo
cd /
runuser -u postgres -- psql -v ON_ERROR_STOP=1 <<'SQL'
CREATE ROLE solomigrate LOGIN;
CREATE ROLE soloapp LOGIN;
CREATE DATABASE solo OWNER solomigrate;
REVOKE ALL ON DATABASE solo FROM PUBLIC;
GRANT CONNECT ON DATABASE solo TO soloapp;
SQL
dsn='host=/var/run/postgresql dbname=solo sslmode=disable'
runuser -u solomigrate -- env DATABASE_URL="$dsn user=solomigrate" /usr/local/bin/l2solo migrate
runuser -u solomigrate -- psql -d solo -v ON_ERROR_STOP=1 <<'SQL'
GRANT USAGE ON SCHEMA public TO soloapp;
GRANT SELECT, UPDATE ON settings TO soloapp;
GRANT SELECT, INSERT ON changes TO soloapp;
SQL
(
umask 077
set -C
printf 'DATABASE_URL="%s user=soloapp"\nLISTEN=127.0.0.1:8088\nADMIN_TOKEN=%s\nOBSERVER_TOKEN=%s\n' "$dsn" "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" > /etc/solo.env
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
