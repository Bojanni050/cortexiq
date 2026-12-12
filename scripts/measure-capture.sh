#!/usr/bin/env bash
set -euo pipefail

# Read-only measurement of the Claude Code capture archive (docs/design-hooks.md,
# "Measurement"). It answers the questions the design set for the review after
# two weeks of capture: how many episodes a day per project, how big they are,
# how many are clipped or split, whether anything from the archive reaches
# consolidation, and whether the archive holds duplicates.
#
# Run it from a machine with `ssh strato-vps`, or on the VPS itself:
#   scripts/measure-capture.sh
#
# Env:
#   CAPTURE_SSH_HOST  ssh target; empty runs docker locally. Default strato-vps.
#   CAPTURE_SINCE     first day to count (YYYY-MM-DD). Default 2026-12-07, the
#                     day the node trial started.
#   CAPTURE_NS        namespace prefix to measure. Default /archief/claude-code.
#   CORTEXIQ_DB_USER / CORTEXIQ_DB_NAME  default cortexiq / cortexiq.
#
# Nothing is written: the session is read-only on the server side
# (default_transaction_read_only), and the statements are SELECTs.

HOST="${CAPTURE_SSH_HOST-strato-vps}"
SINCE="${CAPTURE_SINCE:-2026-12-07}"
NS="${CAPTURE_NS:-/archief/claude-code}"
DBU="${CORTEXIQ_DB_USER:-cortexiq}"
DBN="${CORTEXIQ_DB_NAME:-cortexiq}"

case "$SINCE" in [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]) ;; *) echo "CAPTURE_SINCE must be YYYY-MM-DD" >&2; exit 2 ;; esac
case "$NS" in *[!A-Za-z0-9/_-]*|"") echo "CAPTURE_NS has characters outside A-Za-z0-9/_-" >&2; exit 2 ;; esac

psql_cmd="docker exec -i -e PGOPTIONS=-c\ default_transaction_read_only=on cortexiq-postgres-1 psql -U $DBU -d $DBN -X -v ON_ERROR_STOP=1 -v since=$SINCE -v ns=$NS"
if [ -n "$HOST" ]; then run=(ssh -o ConnectTimeout=15 "$HOST" "$psql_cmd"); else run=(bash -c "$psql_cmd"); fi

"${run[@]}" <<'SQL'
\pset border 1
\echo '== 1. Episodes per day and project (live episodes, by creation day)'
select date(e.created_at) as dag, n.slug as project, count(*) as episodes
from episodes e join namespaces n on n.id = e.namespace_id
where n.slug like :'ns' || '/%' and e.deleted_at is null and e.created_at >= :'since'::date
group by 1, 2 order by 1, 2;

\echo '== 2. Per project: total, days with capture, average per active day, first and last'
select n.slug as project, count(*) as episodes, count(distinct date(e.created_at)) as dagen,
       round(count(*)::numeric / nullif(count(distinct date(e.created_at)), 0), 1) as per_actieve_dag,
       min(e.created_at)::date as eerste, max(e.created_at)::date as laatste
from episodes e join namespaces n on n.id = e.namespace_id
where n.slug like :'ns' || '/%' and e.deleted_at is null and e.created_at >= :'since'::date
group by 1 order by 1;

\echo '== 3. Size: characters per episode, and how many are clipped or split'
select count(*) as episodes,
       percentile_disc(0.5) within group (order by length(content)) as mediaan_tekens,
       percentile_disc(0.9) within group (order by length(content)) as p90_tekens,
       max(length(content)) as max_tekens,
       count(*) filter (where content like '%[…ingekort]%') as ingekort,
       count(*) filter (where content like '%(deel %/%)%') as in_delen,
       count(*) filter (where content not like '%Assistent:%') as zonder_antwoord
from episodes e join namespaces n on n.id = e.namespace_id
where n.slug like :'ns' || '/%' and e.deleted_at is null and e.created_at >= :'since'::date;

\echo '== 4. Does anything from the archive reach consolidation?'
\echo '-- effective switch: an override on an ancestor applies to every descendant'
select n.slug, nc.overrides ->> 'consolidation.enabled' as consolidation_enabled
from namespace_configs nc join namespaces n on n.id = nc.namespace_id
where :'ns' like n.slug || '%' or n.slug like :'ns' || '%' order by n.slug;
\echo '-- facts that cite an archive episode'
select count(distinct fs.fact_id) as feiten_uit_archief
from fact_sources fs join episodes e on e.id = fs.episode_id join namespaces n on n.id = e.namespace_id
where n.slug like :'ns' || '/%';
\echo '-- share of new facts (since the day above) that cite the archive'
select count(*) as nieuwe_feiten_totaal,
       count(*) filter (where exists (select 1 from fact_sources fs join episodes e on e.id = fs.episode_id
                                       join namespaces n on n.id = e.namespace_id
                                       where fs.fact_id = f.id and n.slug like :'ns' || '/%')) as uit_archief
from facts f where f.created_at >= :'since'::date and f.deleted_at is null;
\echo '-- consolidation runs that touched an archive namespace'
select count(*) as runs, max(started_at) as laatste
from consolidation_runs r join namespaces n on n.id = r.namespace_id
where n.slug like :'ns' || '/%' and r.llm_calls > 0;

\echo '== 5. Hygiene: identical episodes within one namespace (should be 0)'
select count(*) as groepen_met_dubbele_inhoud from (
  select e.namespace_id, md5(e.content) from episodes e join namespaces n on n.id = e.namespace_id
  where n.slug like :'ns' || '/%' and e.deleted_at is null
  group by 1, 2 having count(*) > 1) d;
SQL
