-- Run via psql -X -Atq against the paused original and the upgraded copy.
-- Compare privately. Output contains only logical object names, counts and
-- fingerprints. No row contents should be exported to the terminal or logs.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL TIME ZONE 'UTC';
SET LOCAL datestyle = 'ISO, YMD';
SET LOCAL search_path = pg_catalog;
SELECT format(
    'SELECT %L, count(*), md5(coalesce(string_agg(h, '''' ORDER BY h COLLATE "C"), ''''))
       FROM (SELECT md5(row_to_json(r)::text) AS h FROM %I.%I r %s) s',
    logical_name, nspname, relname,
    CASE WHEN relname = 'schema_migrations' THEN 'WHERE left(version,4) <= ''0082''' ELSE '' END)
FROM (
    SELECT n.nspname, c.relname,
           CASE n.nspname WHEN 'tm2' THEN 'at_tm2_' WHEN 'booking_v2' THEN 'trial_' ELSE '' END
           || c.relname AS logical_name
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname IN ('public','tm2','booking_v2') AND c.relkind = 'r'
) tables
ORDER BY logical_name COLLATE "C"
\gexec
SELECT format('SELECT %L, last_value, is_called FROM %I.%I',
    'sequence/' || c.relname, n.nspname, c.relname)
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname IN ('public','tm2','booking_v2') AND c.relkind = 'S'
ORDER BY c.relname COLLATE "C"
\gexec
SELECT 'constraint/' || contype::text, convalidated, count(*) FROM pg_constraint
WHERE connamespace IN (SELECT oid FROM pg_namespace WHERE nspname IN ('public','tm2','booking_v2'))
GROUP BY contype, convalidated ORDER BY contype, convalidated;
ROLLBACK;
