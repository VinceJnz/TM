-- Compare a quiescent 0090 source and the development candidate with psql -X -Atq.
-- Pass -v from0092=true on both sides for an upgrade from 0092.
-- Check new defaults and the new ledger entries separately.
-- Use -v from0094=true for an upgrade from 0094.
-- Use -v from0095=true for the 0096 key migration. Ignore only the new
-- columns and the modified timestamps touched by key assignment.
\if :{?from0095}
\set ledger 0095
\elif :{?from0094}
\set ledger 0094
\elif :{?from0092}
\set ledger 0092
\else
\set ledger 0090
\endif
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL TIME ZONE 'UTC';
SET LOCAL search_path=pg_catalog;
SELECT format(
    'SELECT %L,count(*),md5(coalesce(string_agg(h,'''' ORDER BY h COLLATE "C"),''''))
     FROM (SELECT md5((to_jsonb(r)%s)::text) AS h FROM public.%I r %s) rows',
    relname,
    CASE WHEN :'ledger'='0090' AND relname='at_tm2_events'
         THEN $cols$ - ARRAY['location','trip_type_id','planning_group_id','advertised','capacity','creation_name','creation_start']$cols$
         WHEN :'ledger'='0094' AND relname='at_tm2_booking_policy'
         THEN $cols$ - 'cancellation_penalty_bps'$cols$
         WHEN :'ledger'='0095' AND relname IN ('et_resource','et_access_level','et_access_scope','et_user_account_status')
         THEN $cols$ - ARRAY['system_key','modified']$cols$
         WHEN :'ledger'='0095' AND relname='st_security_admin_guard'
         THEN $cols$ - 'sysadmin_armed'$cols$
         ELSE '' END,
    relname,
    CASE WHEN relname='schema_migrations' THEN format('WHERE left(version,4) <= %L',:'ledger') ELSE '' END)
FROM pg_class
WHERE relnamespace='public'::regnamespace AND relkind IN ('r','v')
  AND (:'ledger'>='0094' OR relname <> 'at_tm2_booking_policy')
  AND (:'ledger'>='0092' OR relname NOT IN ('at_tm2_trip_updates','at_tm2_trip_replies','at_tm2_trip_volunteers'))
ORDER BY relname COLLATE "C"
\gexec
SELECT format('SELECT %L,last_value,is_called FROM public.%I','sequence/'||relname,relname)
FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='S' AND (:'ledger'>='0092' OR relname <> 'at_tm2_trip_updates_id_seq')
ORDER BY relname COLLATE "C"
\gexec
SELECT 'booking_totals',count(*),sum(booking_price),sum(amount_paid) FROM public.at_bookings;
SELECT 'payment_totals',count(*),sum(amount) FROM public.at_payments;
SELECT 'refund_totals',count(*),sum(amount) FROM public.at_refunds;
SELECT 'fee_totals',count(*),sum(amount) FROM public.at_trip_costs;
ROLLBACK;
