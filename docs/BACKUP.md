# Backup and restore

CortexIQ keeps everything in Postgres, so a backup is a Postgres dump. Two things
are worth backing up and they live in different places:

- the **database** — episodes, facts, namespaces, goals, hypotheses,
  contradictions, failures, causal links, consolidation history;
- the **configuration** — `/opt/cortexiq/.env` and `docker-compose.prod.yml`, which
  hold secrets and are intentionally not in Git.

`cortexiq export` (JSON Lines) is for *migration* between instances, not for
disaster recovery: it excludes embeddings and operational tables.

> **Upgrading a deployment created before the rebrand?** See
> [`docs/MIGRATION.md`](MIGRATION.md) for the move off the old `/opt/stash`
> layout, database and systemd units.

## Daily backup

On the VPS, from `/opt/cortexiq`:

```bash
/opt/cortexiq/scripts/backup-prod.sh
```

It writes `cortexiq-<timestamp>.dump` (Postgres custom format), plus a `.toc`
contents listing and a `.sha256` checksum, into `/opt/cortexiq/backups`. It fails
if the dump is empty, which catches a `pg_dump` that died mid-run.

A dump holds the whole memory, so the script writes with `umask 077` (files
`600`). A backup directory from before that is still open; close it once with
`chmod 700 /opt/cortexiq/backups && chmod -R go-rwx /opt/cortexiq/backups`.

Each memoryspace is a database of its own and gets its own file next to the main
one, with the same timestamp: `cortexiq-<timestamp>.memoryspace-<name>.dump`.

### Retention

`BACKUP_RETENTION_DAYS` (default `7`, `0` keeps everything) prunes local dumps
older than that on every successful run.

### Off-box copy

A backup on the same disk does not survive disk loss. Set `BACKUP_REMOTE` to an
rsync target and copy happens automatically:

```bash
BACKUP_REMOTE=backup@other-host:/srv/cortexiq-backups/ /opt/cortexiq/scripts/backup-prod.sh
```

`rsync` must be installed; if it is missing the run warns and continues.

## Schedule it (systemd timer)

```bash
cd /opt/cortexiq
CORTEXIQ_DIR=/opt/cortexiq ./scripts/install-backup-timer.sh
```

This installs and starts `cortexiq-backup.timer` (daily at 03:30 with a random
delay; `Persistent=true` catches up after downtime). Check it:

```bash
systemctl list-timers cortexiq-backup.timer
systemctl start cortexiq-backup.service      # run one now
journalctl -u cortexiq-backup.service -n 50  # last run output
```

## Restore

Restore is destructive and asks for confirmation. It stops the app, restores
into the existing database, and starts the app again. Given the main dump it also
restores every memoryspace dumped with it, creating a database that is gone:

```bash
/opt/cortexiq/scripts/restore-prod.sh /opt/cortexiq/backups/cortexiq-<timestamp>.dump --confirm
```

To put back one memoryspace and leave everything else as it is, name its dump:

```bash
/opt/cortexiq/scripts/restore-prod.sh /opt/cortexiq/backups/cortexiq-<timestamp>.memoryspace-<name>.dump --confirm
```

Afterwards, verify before trusting it:

```bash
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18101/healthz   # expect 200
```

### Restore drill

Do this on a throwaway database, not in production, at least once:

```bash
# 1. create an empty database on the same server
docker compose -f docker-compose.prod.yml exec -T postgres \
  createdb -U cortexiq cortexiq_restore_test

# 2. load the dump into it
cat /opt/cortexiq/backups/cortexiq-<timestamp>.dump | \
  docker compose -f docker-compose.prod.yml exec -T postgres \
  pg_restore --no-owner -U cortexiq -d cortexiq_restore_test

# 3. sanity-check a couple of counts
docker compose -f docker-compose.prod.yml exec -T postgres \
  psql -U cortexiq -d cortexiq_restore_test -c \
  'select (select count(*) from facts) as facts, (select count(*) from episodes) as episodes'

# 4. drop it
docker compose -f docker-compose.prod.yml exec -T postgres \
  dropdb -U cortexiq cortexiq_restore_test
```

An untested backup is a hope, not a backup. Run the drill after any change to
the schema or the backup scripts.

## Configuration backup

The database dump does not include the compose file or `.env`. Copy them
separately (they contain secrets, so treat the copy as a secret):

```bash
install -m 0600 /opt/cortexiq/.env              /opt/cortexiq/backups/env-$(date -u +%F)
install -m 0600 /opt/cortexiq/docker-compose.prod.yml /opt/cortexiq/backups/compose-$(date -u +%F)
```
