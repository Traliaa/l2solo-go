#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
: "${DATABASE_URL:?set DATABASE_URL for an isolated world database}"
if [ -n "${MIGRATION_URL:-}" ]; then
  DATABASE_URL="$MIGRATION_URL" ./bin/l2solo migrate
  unset MIGRATION_URL
fi
exec ./bin/l2solo game
