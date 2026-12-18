#!/usr/bin/env bash
# Production helper (Raspberry Pi). Uses docker-compose.yml + docker-compose.prod.yml.
# (The override file is NOT loaded because the files are listed with -f.)
#
#   ./prod.sh            Build and start everything in the background, then show status
#   ./prod.sh down       Stop and remove the containers (data in the volume is kept)
#   ./prod.sh logs       Follow logs of all services (Ctrl+C to stop following)
#   ./prod.sh log_back   Follow logs of the backend only (Ctrl+C to stop following)
#   ./prod.sh psql       Open a psql shell in the database as the admin user
#   ./prod.sh backup     Dump the database to backups/vocab_<date>_<time>.sql
#   ./prod.sh config     Show the merged prod config
#   ./prod.sh help       Show this help
set -euo pipefail

# Project root = folder of this script, wherever it is called from.
cd "$(dirname "$0")"

compose() {
  docker compose -f docker-compose.yml -f docker-compose.prod.yml "$@"
}

usage() {
  sed -n '5,12p' "$0" | sed 's/^# \{0,1\}//'
}

cmd="${1:-up}"

case "$cmd" in
  help|-h) usage; exit 0 ;;
esac

if [ ! -f .env ]; then
  echo ".env not found. Copy .env.example to .env and set real values first." >&2
  exit 1
fi

case "$cmd" in
  up)
    compose up -d --build
    compose ps
    ;;
  down)
    # No -v: the database volume is kept.
    compose down
    ;;
  logs)
    compose logs -f
    ;;
  log_back)
    compose logs -f backend
    ;;
  psql)
    # Single quotes: $POSTGRES_USER / $POSTGRES_DB are expanded inside the container.
    compose exec db sh -c 'psql -U "$POSTGRES_USER" "$POSTGRES_DB"'
    ;;
  backup)
    mkdir -p backups
    file="backups/vocab_$(date +%F_%H%M%S).sql"
    # -T: no TTY, so the dump goes cleanly into the file.
    compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' > "$file" \
      || { rm -f "$file"; echo "Backup failed." >&2; exit 1; }
    echo "Backup written to $file"
    ;;
  config)
    compose config
    ;;
  *)
    echo "Unknown command: $cmd" >&2
    usage
    exit 1
    ;;
esac
