#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SERVER_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
cd "$SERVER_DIR"

if [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env
  set +a
fi

if [ ! -x ./build/cny-warden-api ]; then
  echo "Missing server/build/cny-warden-api; run: pnpm backend:build" >&2
  exit 1
fi

mkdir -p data logs
exec ./build/cny-warden-api
