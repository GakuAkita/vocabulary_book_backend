#!/bin/bash
# Update Postgres to the newest minor version of its tag (e.g. postgres:18 -> latest 18.x).
# For the Raspberry Pi (production). Run from anywhere:
#   bash scripts/update-postgres.sh
#
# Steps: show version -> back up -> pull image -> restart db only if the image changed -> show version.
# Stops at the first failure, so nothing is updated without a successful backup.
set -euo pipefail

cd "$(dirname "$0")/.."   # project root, wherever the script is called from

compose() {
  docker compose -f docker-compose.yml -f docker-compose.prod.yml "$@"
}

# --- 1. Current state ---------------------------------------------------------
cid=$(compose ps -q db)
if [ -z "$cid" ]; then
  echo "ERROR: db container is not running. Start it first: docker compose up -d db" >&2
  exit 1
fi
image=$(docker inspect --format '{{.Config.Image}}' "$cid")   # e.g. postgres:18
old_id=$(docker inspect --format '{{.Image}}' "$cid")

echo "== Current version ($image)"
compose exec -T db postgres --version

# --- 2. Backup ----------------------------------------------------------------
mkdir -p backups
umask 077                                   # backup readable only by you
file="backups/db-$(date +%Y-%m-%d_%H%M%S).dump"
echo "== Backing up to $file"
# Single quotes: $POSTGRES_USER/$POSTGRES_DB are expanded inside the container,
# from the same values Postgres itself uses (same idea as $$ in the healthcheck).
compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -Fc "$POSTGRES_DB"' > "$file"
if [ ! -s "$file" ]; then
  echo "ERROR: backup is empty, aborting." >&2
  exit 1
fi
echo "   $(du -h "$file" | cut -f1) written"

# --- 3. Pull ------------------------------------------------------------------
echo "== Pulling newest $image"
compose pull db
new_id=$(docker image inspect --format '{{.Id}}' "$image")

if [ "$old_id" = "$new_id" ]; then
  echo "== Already up to date. Nothing restarted."
  exit 0
fi

# --- 4. Restart with the new image --------------------------------------------
echo "== New image found, recreating db (data in postgres-data/ is kept)"
compose up -d --wait db                     # --wait: return only once the healthcheck passes

echo "== New version"
compose exec -T db postgres --version
echo "== Done. Backup: $file"
