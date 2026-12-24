-- Consolidation used to date every fact at the moment it was written down. This
-- moves valid_from back to the earliest source episode.
--
-- Only rows whose valid_from was set automatically are touched: consolidated (or
-- from before facts had an origin) and within a minute of created_at. A
-- valid_from that a caller or an import chose stays as it is. updated_at is left
-- alone on purpose.
--
-- Running it again changes nothing. Take a verified backup first. Deploy the
-- consolidation change before running it, or new facts get the old dating again.
--
--   psql -U cortexiq -d cortexiq -v ON_ERROR_STOP=1 < backfill-fact-valid-from.sql
--
-- Count only (changes nothing):  psql ... -v dry_run=1
\if :{?dry_run}
\else
  \set dry_run 0
\endif

BEGIN;

CREATE TEMP TABLE valid_from_backfill ON COMMIT DROP AS
SELECT f.id, f.namespace_id, f.valid_from AS old_value, s.first AS new_value
  FROM facts f
  JOIN (SELECT fs.fact_id, MIN(e.occurred_at) AS first
          FROM fact_sources fs
          JOIN episodes e ON e.id = fs.episode_id
         GROUP BY fs.fact_id) s ON s.fact_id = f.id
 WHERE (f.origin = 'consolidation' OR f.origin IS NULL)
   AND f.valid_from BETWEEN f.created_at - interval '1 minute' AND f.created_at + interval '1 minute'
   AND s.first < f.valid_from;

SELECT n.slug,
       count(*)                                                                   AS facts,
       count(*) FILTER (WHERE b.old_value - b.new_value > interval '1 day')       AS more_than_a_day,
       min(b.new_value)::date                                                     AS earliest
  FROM valid_from_backfill b
  JOIN namespaces n ON n.id = b.namespace_id
 GROUP BY n.slug
 ORDER BY more_than_a_day DESC, facts DESC;

UPDATE facts f SET valid_from = b.new_value
  FROM valid_from_backfill b
 WHERE f.id = b.id;

\if :dry_run
  ROLLBACK;
\else
  COMMIT;
\endif
