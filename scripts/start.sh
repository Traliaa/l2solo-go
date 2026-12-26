#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ -n "${DATABASE_URL:-}" ]; then
  : "${OIDC_ISSUER:?OIDC_ISSUER required}" "${OIDC_ADMIN_SUBJECTS:?OIDC_ADMIN_SUBJECTS required}"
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
  printf 'DB_PASSWORD=%s\n' "$db" > .env
fi
exec docker compose up -d --build --wait
