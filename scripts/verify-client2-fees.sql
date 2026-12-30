-- Compare the 0084 database and the candidate while writers are paused.
-- Use psql -X -qAt on each and compare the two outputs privately. This checks
-- every pre-existing logical relation, including the four compatibility views.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL TIME ZONE 'UTC';
SET LOCAL search_path=pg_catalog;
SELECT format(
    'SELECT %L,count(*),md5(coalesce(string_agg(h,'''' ORDER BY h COLLATE "C"),''''))
     FROM (SELECT md5((to_jsonb(r) %s)::text) AS h FROM public.%I r %s) rows',
    relname,
    CASE WHEN relname='at_trips' THEN '- ''fee_type''' ELSE '' END,
    relname,
    CASE WHEN relname='schema_migrations' THEN 'WHERE left(version,4) <= ''0084''' ELSE '' END)
FROM pg_class
WHERE relnamespace='public'::regnamespace AND relkind IN ('r','v')
  AND relname NOT IN ('at_cost_groups','at_fee_rates','at_tm2_product_cost_groups',
      'at_tm2_product_variants','at_tm2_variant_eligibility','st_membership_policy')
ORDER BY relname COLLATE "C"
\gexec
SELECT 'booking_totals',count(*),sum(booking_price),sum(amount_paid) FROM public.at_bookings;
SELECT 'payment_totals',count(*),sum(amount) FROM public.at_payments;
SELECT 'refund_totals',count(*),sum(amount) FROM public.at_refunds;
SELECT 'fee_totals',count(*),sum(amount) FROM public.at_trip_costs;
ROLLBACK;
