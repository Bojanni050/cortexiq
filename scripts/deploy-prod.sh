#!/usr/bin/env bash
# Deploy one released version of CortexIQ on the production server:
#
#   cortexiq-deploy 0.1.101
#
# It pulls the image while the old version still serves, stops the two app
# containers, takes a verified dump, bumps CORTEXIQ_IMAGE_TAG and checks that the
# new version answers. A failure before the tag bump starts the old version
# again. After the bump nothing is rolled back by itself: a migration may already
# have changed the database.
#
# Install it outside the checkout, because cortexiq-sync-checkout moves
# /opt/cortexiq to another tag as soon as .env changes:
#
#   install -m 755 scripts/deploy-prod.sh /usr/local/bin/cortexiq-deploy
#
# Env:
#   CORTEXIQ_DIR          deployment dir; default /opt/cortexiq
#   COMPOSE_FILE          default docker-compose.prod.yml
#   DEPLOY_WAIT_SECONDS   how long the new version may take to answer; default 120
set -euo pipefail

CORTEXIQ_DIR="${CORTEXIQ_DIR:-/opt/cortexiq}"
COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.prod.yml}"
WAIT="${DEPLOY_WAIT_SECONDS:-120}"
PAUSE="${DEPLOY_POLL_SECONDS:-5}"

current=""
switched=0

say() { printf '%s\n' "$*" || true; }
die() { say "ERROR: $*" >&2; exit 1; }
dc() { docker compose -f "$COMPOSE_FILE" "$@"; }

image_tag() {
  sed -n 's/^CORTEXIQ_IMAGE_TAG=//p' .env | head -n 1 | tr -d "\"' \r"
}

# http_code prints the status of a published container port, or 000.
http_code() {
  local addr
  addr="$(dc port "$1" "$2" 2>/dev/null)" || { echo 000; return; }
  curl -s -o /dev/null -m 5 -w '%{http_code}' "http://$addr$3" 2>/dev/null || true
}

# healthy reports whether version $1 is running and answering.
healthy() {
  local out running code
  out="$(dc exec -T cortexiq /cortexiq version 2>/dev/null)" || return 1
  [[ "${out%%$'\n'*}" == "cortexiq v$1" ]] || return 1
  running=" $(dc ps --status running --services 2>/dev/null | tr '\n' ' ')"
  [[ "$running" == *" cortexiq "* && "$running" == *" cortexiq-ui "* ]] || return 1
  [[ "$(http_code cortexiq-ui 9090 /ui/)" == 200 ]] || return 1
  code="$(http_code cortexiq 8080 /mcp)"
  [[ -n "$code" && "$code" != 000 ]]
}

# wait_healthy asks for two good answers in a row, so a container that starts and
# then crashes does not pass.
wait_healthy() {
  local deadline=$((SECONDS + WAIT)) good=0
  while true; do
    if healthy "$1"; then good=$((good + 1)); else good=0; fi
    if ((good >= 2)); then return 0; fi
    # A first good answer just before the deadline still gets its second one.
    if ((good == 0 && SECONDS >= deadline)); then return 1; fi
    sleep "$PAUSE"
  done
}

restore() {
  local code=$?
  set +e
  if ((switched == 0)); then
    say "Failed before the switch. Starting $current again." >&2
    dc up -d cortexiq cortexiq-ui || say "ERROR: could not start $current; the app is DOWN" >&2
  fi
  exit "$code"
}

main() {
  # docker compose exec reads stdin. Without this it swallows whatever feeds the
  # shell, such as the rest of a script sent over ssh.
  exec </dev/null
  trap '' PIPE

  (($# == 1)) || die "usage: $(basename "$0") <version>, for example 0.1.101"
  local version="${1#v}"
  [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "not a version: $1"

  cd "$CORTEXIQ_DIR"
  [[ -f .env && -f "$COMPOSE_FILE" ]] || die "no .env or $COMPOSE_FILE in $CORTEXIQ_DIR"
  if command -v flock >/dev/null 2>&1; then
    exec 9>"${TMPDIR:-/tmp}/cortexiq-deploy.lock"
    flock -n 9 || die "another deploy is running"
  fi

  current="$(image_tag)"
  [[ -n "$current" ]] || die "no CORTEXIQ_IMAGE_TAG in .env"
  if [[ "$current" == "$version" ]]; then
    wait_healthy "$version" || die ".env already says $version, but it is not answering; see: docker compose -f $COMPOSE_FILE ps"
    say "$version is already deployed and answering. Nothing changed."
    return 0
  fi
  local backup_script="$CORTEXIQ_DIR/scripts/backup-prod.sh"
  [[ -f "$backup_script" ]] || die "missing $backup_script"

  say "Deploying $current -> $version"
  # The tag is passed inline: .env still names the old version, so a plain pull
  # would fetch the old image.
  CORTEXIQ_IMAGE_TAG="$version" dc pull cortexiq cortexiq-ui ||
    die "cannot pull $version (is the Release workflow finished?); nothing changed"

  trap restore EXIT
  trap 'exit 130' INT TERM HUP
  say "Stopping the app"
  dc stop cortexiq cortexiq-ui

  say "Backing up the database"
  local log dump
  log="$(CORTEXIQ_DIR="$CORTEXIQ_DIR" COMPOSE_FILE="$COMPOSE_FILE" bash "$backup_script" 2>&1)" || {
    say "$log" >&2
    die "backup failed"
  }
  dump="$(sed -n 's/^Backup verified: //p' <<<"$log")"
  [[ -n "$dump" ]] || die "the backup script did not report a verified dump"
  say "Backup verified: $dump"

  cp -p .env ".env.bak-pre$version"
  sed -i "s/^CORTEXIQ_IMAGE_TAG=.*/CORTEXIQ_IMAGE_TAG=$version/" .env
  [[ "$(image_tag)" == "$version" ]] || die "could not set CORTEXIQ_IMAGE_TAG in .env"
  switched=1

  say "Starting $version"
  if ! dc up -d || ! wait_healthy "$version"; then
    say "ERROR: $version is not answering. Nothing was rolled back." >&2
    say "  logs:     docker compose -f $COMPOSE_FILE logs --since 5m cortexiq cortexiq-ui" >&2
    say "  rollback: $(basename "$0") $current   (migrations are not undone)" >&2
    say "  database: $dump" >&2
    exit 1
  fi

  say "Deployed $version. Previous version: $current. Backup: $dump"
}

# main is called last, so bash has read the whole file before anything runs.
main "$@"
