#!/usr/bin/env bash
set -euo pipefail

# Destructive restore. A backup path and --confirm are both required.
#
# Given the main dump (cortexiq-<timestamp>.dump) it restores the main database
# and every memoryspace dumped along with it. Given one memoryspace dump
# (cortexiq-<timestamp>.memoryspace-<name>.dump) it restores that memoryspace only.
#
#   CORTEXIQ_DIR, CORTEXIQ_DB_USER, CORTEXIQ_DB_NAME and CORTEXIQ_APP_SERVICE/
#   CORTEXIQ_UI_SERVICE default to the production values.
CORTEXIQ_DIR="${CORTEXIQ_DIR:-/opt/cortexiq}"
COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.prod.yml}"
DB_USER="${CORTEXIQ_DB_USER:-cortexiq}"
DB_NAME="${CORTEXIQ_DB_NAME:-cortexiq}"
APP_SERVICE="${CORTEXIQ_APP_SERVICE:-cortexiq}"
UI_SERVICE="${CORTEXIQ_UI_SERVICE:-cortexiq-ui}"

if [[ "${2:-}" != "--confirm" || -z "${1:-}" ]]; then
  echo "Usage: $0 $CORTEXIQ_DIR/backups/cortexiq-<timestamp>.dump --confirm" >&2
  exit 2
fi

backup="$1"
cd "$CORTEXIQ_DIR"
test -s "$backup"
restore="/tmp/cortexiq-restore-$$.dump"

dc() { docker compose -f "$COMPOSE_FILE" "$@" </dev/null; }
query() { dc exec -T postgres psql -U "$DB_USER" -d "$DB_NAME" -At -v ON_ERROR_STOP=1 -c "$1"; }

# Copy the dump into the container rather than piping it in: a pipe makes cat
# receive SIGPIPE and pipefail then aborts the script.
check_dump() {
  test -s "$1"
  dc cp "$1" "postgres:$restore" >/dev/null
  dc exec -T postgres pg_restore --list "$restore" >/dev/null
}

# restore_database <dump> <database>
restore_database() {
  check_dump "$1"
  dc exec -T postgres \
    pg_restore --clean --if-exists --no-owner -U "$DB_USER" -d "$2" "$restore"
  dc exec -T postgres rm -f "$restore"
}

# restore_memoryspace <dump> puts one memoryspace back, creating its database if
# it is gone. The main database says which database a name belongs to.
restore_memoryspace() {
  local name database host
  name="${1##*.memoryspace-}"
  name="${name%.dump}"
  if [[ ! "$name" =~ ^[a-z][a-z0-9-]*$ ]]; then
    echo "Cannot read a memoryspace name from $1" >&2
    return 1
  fi
  database="$(query "SELECT database FROM memoryspaces WHERE name = '$name'")"
  if [[ -z "$database" ]]; then
    echo "Memoryspace $name is not registered in the main database; restore the main dump of the same time first" >&2
    return 1
  fi
  host="$(query "SELECT coalesce(to_jsonb(m)->>'host', '') FROM memoryspaces m WHERE name = '$name'")"
  if [[ -n "$host" ]]; then
    echo "Memoryspace $name lives on $host; this script only restores to the Postgres of this deployment. Restore it there by hand, or clear its host first" >&2
    return 1
  fi
  if [[ -z "$(query "SELECT 1 FROM pg_database WHERE datname = '$database'")" ]]; then
    dc exec -T postgres createdb -U "$DB_USER" "$database"
  fi
  echo "Restoring memoryspace $name into $database"
  restore_database "$1" "$database"
}

shopt -s nullglob
if [[ "$backup" == *.memoryspace-*.dump ]]; then
  main=""
  spaces=("$backup")
else
  main="$backup"
  spaces=("${backup%.dump}".memoryspace-*.dump)
fi

# Every dump is read before anything is stopped or replaced.
for dump in ${main:+"$main"} ${spaces[@]+"${spaces[@]}"}; do
  check_dump "$dump"
done

if [[ -n "$main" ]]; then
  echo "WARNING: this replaces the current CortexIQ database with $main, and ${#spaces[@]} memoryspace(s)"
else
  echo "WARNING: this replaces one memoryspace with $backup"
fi
dc stop "$APP_SERVICE" "$UI_SERVICE"

if [[ -n "$main" ]]; then
  restore_database "$main" "$DB_NAME"
fi
for dump in ${spaces[@]+"${spaces[@]}"}; do
  restore_memoryspace "$dump"
done

# A memoryspace without a dump next to the main one keeps what it had, or is
# missing altogether. Say which, instead of reporting a complete restore.
if [[ -n "$main" && "$(query "SELECT to_regclass('public.memoryspaces') IS NOT NULL")" == "t" ]]; then
  while read -r name; do
    [[ -n "$name" ]] || continue
    if [[ ! -s "${main%.dump}.memoryspace-$name.dump" ]]; then
      echo "WARNING: memoryspace $name has no dump from this backup and was not restored" >&2
    fi
  done <<<"$(query "SELECT name FROM memoryspaces")"
fi

dc up -d "$APP_SERVICE" "$UI_SERVICE"
echo "Restore complete. Verify /healthz and the dashboard before normal use."
