#!/usr/bin/env bash
set -euo pipefail

# A dump holds the whole memory: only the user running the backup may read it.
umask 077

# Full logical backup of the production Postgres database, and of every
# memoryspace (each is a database of its own).
# Run on the VPS from the deployment directory, or set CORTEXIQ_DIR.
#
# Env:
#   CORTEXIQ_DIR           deployment dir; default /opt/cortexiq
#   COMPOSE_FILE           default docker-compose.prod.yml
#   BACKUP_DIR             default $CORTEXIQ_DIR/backups
#   BACKUP_RETENTION_DAYS  default 7  (0 keeps everything)
#   BACKUP_REMOTE          optional rsync target, e.g. user@host:/srv/cortexiq-backups/
#   CORTEXIQ_DB_USER       Postgres role; default cortexiq
#   CORTEXIQ_DB_NAME       Postgres database; default cortexiq
CORTEXIQ_DIR="${CORTEXIQ_DIR:-/opt/cortexiq}"
COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.prod.yml}"
BACKUP_DIR="${BACKUP_DIR:-$CORTEXIQ_DIR/backups}"
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-7}"
DB_USER="${CORTEXIQ_DB_USER:-cortexiq}"
DB_NAME="${CORTEXIQ_DB_NAME:-cortexiq}"

cd "$CORTEXIQ_DIR"
mkdir -p "$BACKUP_DIR"

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
backup="$BACKUP_DIR/cortexiq-$timestamp.dump"

# Every docker compose call reads /dev/null: exec -T reads stdin and would
# swallow the rest of a script that is being piped into the shell.
query() {
  docker compose -f "$COMPOSE_FILE" exec -T postgres \
    psql -U "$DB_USER" -d "$DB_NAME" -At -v ON_ERROR_STOP=1 -c "$1" </dev/null
}

# dump_database <database> <file> writes the dump, its contents listing and its
# checksum, and copies them off the box.
dump_database() {
  local database="$1" file="$2" verify="/tmp/cortexiq-verify-$$.dump"
  echo "Creating $file"
  docker compose -f "$COMPOSE_FILE" exec -T postgres \
    pg_dump -U "$DB_USER" -d "$database" -Fc > "$file" </dev/null

  # A dump that pg_dump could not finish would be empty or unreadable; fail loudly.
  test -s "$file"

  # Verify by reading the dump inside the container. Piping it in via stdin is
  # avoided on purpose: cat then receives SIGPIPE and pipefail aborts the script.
  docker compose -f "$COMPOSE_FILE" cp "$file" "postgres:$verify" >/dev/null </dev/null
  docker compose -f "$COMPOSE_FILE" exec -T postgres pg_restore --list "$verify" > "$file.toc" </dev/null
  docker compose -f "$COMPOSE_FILE" exec -T postgres rm -f "$verify" </dev/null
  sha256sum "$file" > "$file.sha256"

  # Off-box copy is optional but strongly recommended: a backup on the same disk
  # does not survive disk loss. rsync must be installed for this to work.
  if [[ -n "${BACKUP_REMOTE:-}" ]]; then
    if command -v rsync >/dev/null 2>&1; then
      rsync -az --partial "$file" "$file.toc" "$file.sha256" "$BACKUP_REMOTE"
      echo "Copied to $BACKUP_REMOTE"
    else
      echo "WARNING: BACKUP_REMOTE is set but rsync is not installed; off-box copy skipped" >&2
    fi
  fi
}

dump_database "$DB_NAME" "$backup"

# The memoryspaces, one "name|database|host" per line. A deployment from before
# they existed has no table, and one from before they could live on another
# server has no host column; neither is an error.
spaces=""
if [[ "$(query "SELECT to_regclass('public.memoryspaces') IS NOT NULL")" == "t" ]]; then
  spaces="$(query "SELECT name, database, coalesce(to_jsonb(m)->>'host', '') FROM memoryspaces m ORDER BY name")"
fi
elsewhere=()
while IFS='|' read -r name database host; do
  [[ -n "$name" ]] || continue
  if [[ -n "$host" ]]; then
    elsewhere+=("$name on $host")
    continue
  fi
  file="$BACKUP_DIR/cortexiq-$timestamp.memoryspace-$name.dump"
  dump_database "$database" "$file"
  echo "Memoryspace $name backed up: $file"
done <<<"$spaces"

# Retention: drop local dumps (and their sidecars) older than RETENTION_DAYS.
if [[ "$RETENTION_DAYS" -gt 0 ]]; then
  find "$BACKUP_DIR" -maxdepth 1 -type f \
    \( -name 'cortexiq-*.dump*' \) -mtime +"$RETENTION_DAYS" -delete
  echo "Pruned local backups older than ${RETENTION_DAYS}d"
fi

# This script reaches only the Postgres of this deployment. Everything it can
# back up is done by now; what it cannot must not pass for a complete backup.
if [[ ${#elsewhere[@]} -gt 0 ]]; then
  printf 'ERROR: memoryspace %s is on another server and was NOT backed up\n' "${elsewhere[@]}" >&2
  exit 1
fi

echo "Backup verified: $backup"
echo "Contents: $backup.toc"
echo "Checksum: $backup.sha256"
