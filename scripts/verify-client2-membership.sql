-- Compare paused 0089 source and 0090 candidate with psql -X -Atq.
-- Supply resource_max, grant_max and audit_max from the source on BOTH runs.
-- Verify new resource, grants and audit events separately before resuming writes.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL TIME ZONE 'UTC';
SET LOCAL search_path=pg_catalog;
SELECT format(
    'SELECT %L,count(*),md5(coalesce(string_agg(h,'''' ORDER BY h COLLATE "C"),''''))
     FROM (SELECT md5(to_jsonb(r)::text) AS h FROM public.%I r %s) rows',
    relname,relname,
    CASE relname
        WHEN 'schema_migrations' THEN 'WHERE left(version,4) <= ''0089'''
        WHEN 'et_resource' THEN 'WHERE id <= ' || :'resource_max'::bigint
        WHEN 'st_group_resource' THEN 'WHERE id <= ' || :'grant_max'::bigint
        WHEN 'at_security_audit' THEN 'WHERE id <= ' || :'audit_max'::bigint
        ELSE '' END)
FROM pg_class
WHERE relnamespace='public'::regnamespace AND relkind IN ('r','v')
  AND relname NOT IN ('at_tm2_membership_applications','at_tm2_membership_pricing')
ORDER BY relname COLLATE "C"
\gexec
SELECT format('SELECT %L,last_value,is_called FROM public.%I','sequence/'||relname,relname)
FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='S' AND relname <> 'at_tm2_membership_applications_id_seq'
  AND relname NOT IN ('et_resource_id_seq','st_group_resource_id_seq','at_security_audit_id_seq')
ORDER BY relname COLLATE "C"
\gexec
SELECT 'booking_totals',count(*),sum(booking_price),sum(amount_paid) FROM public.at_bookings;
SELECT 'payment_totals',count(*),sum(amount) FROM public.at_payments;
SELECT 'refund_totals',count(*),sum(amount) FROM public.at_refunds;
SELECT 'fee_totals',count(*),sum(amount) FROM public.at_trip_costs;
ROLLBACK;
