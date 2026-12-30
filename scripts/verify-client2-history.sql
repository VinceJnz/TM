-- Run with psql -X -qAt against the 0087 source and 0088 candidate while
-- writers are stopped. Compare privately, including the original migration ledger.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL TIME ZONE 'UTC';
SET LOCAL search_path=pg_catalog;
SELECT format(
    'SELECT %L,count(*),md5(coalesce(string_agg(h,'''' ORDER BY h COLLATE "C"),''''))
     FROM (SELECT md5(to_jsonb(r)::text) AS h FROM public.%I r %s) rows',
    relname,relname,
    CASE WHEN relname='schema_migrations' THEN 'WHERE left(version,4) <= ''0087''' ELSE '' END)
FROM pg_class
WHERE relnamespace='public'::regnamespace AND relkind IN ('r','v')
  AND relname NOT IN ('at_tm2_history_import','vt_tm2_history_events','vt_tm2_history_bookings')
ORDER BY relname COLLATE "C"
\gexec
SELECT format('SELECT %L,last_value,is_called FROM public.%I','sequence/'||relname,relname)
FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='S'
ORDER BY relname COLLATE "C"
\gexec
SELECT 'booking_totals',count(*),sum(booking_price),sum(amount_paid) FROM public.at_bookings;
SELECT 'payment_totals',count(*),sum(amount) FROM public.at_payments;
SELECT 'refund_totals',count(*),sum(amount) FROM public.at_refunds;
SELECT 'fee_totals',count(*),sum(amount) FROM public.at_trip_costs;
ROLLBACK;
