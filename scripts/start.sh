#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ -n "${DATABASE_URL:-}" ]; then
  : "${ADMIN_TOKEN:?ADMIN_TOKEN required}"
  binary=${SOLO_BIN:-./bin/l2solo}
  if [ ! -x "$binary" ]; then make build; fi
  DATABASE_URL="${MIGRATION_URL:-$DATABASE_URL}" "$binary" migrate
  unset MIGRATION_URL
  exec "$binary" all
fi
if [ ! -e .env ]; then
  umask 077
  set -C
  db=$(openssl rand -hex 32)
  admin=$(openssl rand -hex 32)
  observer=$(openssl rand -hex 32)
  printf 'DB_PASSWORD=%s\nADMIN_TOKEN=%s\nOBSERVER_TOKEN=%s\n' "$db" "$admin" "$observer" > .env
fi
exec docker compose up -d --build --wait
