-- Coordinated API cutover. The runner wraps this file and its ledger entry in
-- one transaction. Keep table identities, foreign keys, triggers and sequences.
DO $migration$
DECLARE
    dest text := current_schema();
    suffix text := CASE WHEN dest = 'public' THEN '' ELSE '_' || md5(dest) END;
    src text := 'tm2' || suffix;
    trial text := 'booking_v2' || suffix;
    active_tables text[] := ARRAY[
        'answer_access_log', 'booking_lines', 'booking_payment_attempts',
        'bookings', 'event_cancellation_exceptions', 'event_products',
        'event_reserved_dates', 'event_response_holds', 'event_variants',
        'events', 'manual_membership_payments', 'membership_cycles',
        'membership_purchases', 'membership_terms', 'participant_answers',
        'participant_cancellations', 'participants', 'payments',
        'product_groups', 'products', 'questionnaire_revisions',
        'questionnaires', 'refunds', 'stock_pools',
        'variant_rates', 'variants'];
    archived_tables text[] := ARRAY[
        'at_booking_orders', 'at_inventory', 'at_inventory_quote_lines',
        'at_inventory_variant_prices', 'at_inventory_variants', 'at_inventory_voucher_uses',
        'at_inventory_vouchers', 'at_lodge_allocations', 'at_membership_order_people',
        'at_membership_plans', 'at_membership_prices', 'at_reservation_checkout',
        'at_reservation_payments', 'at_reservation_refunds', 'at_trip_attendance',
        'at_trip_entry_prices', 'at_trip_entry_variants', 'at_trip_inventory',
        'at_trip_inventory_selections', 'at_trip_inventory_variants', 'at_trip_order_people',
        'at_trips', 'et_inventory_categories'];
    expected text[];
    origin text;
    prefix text;
    tbl text;
    fn record;
    body text;
    moved oid[] := '{}';
    original_path text := current_setting('search_path');
BEGIN
    PERFORM set_config('search_path', 'pg_catalog', true);
    FOREACH origin IN ARRAY ARRAY[src, trial] LOOP
        IF origin = trial AND to_regnamespace(trial) IS NULL THEN
            CONTINUE;
        END IF;
        expected := CASE WHEN origin = src THEN active_tables ELSE archived_tables END;
        prefix := CASE WHEN origin = src THEN 'at_tm2_' ELSE 'trial_' END;
        -- Reject drift, including unexpected routines, before executing any
        -- definition. A name collision also aborts the entire migration.
        IF EXISTS (SELECT 1 FROM pg_class WHERE relnamespace = origin::regnamespace
                   AND relkind = 'r' AND NOT relname = ANY(expected))
           OR (SELECT count(*) FROM pg_proc WHERE pronamespace = origin::regnamespace)
              <> (CASE WHEN origin = src THEN 52 ELSE 2 END)
           OR EXISTS (SELECT 1 FROM pg_proc WHERE pronamespace = origin::regnamespace
                      AND (proowner <> current_user::regrole OR prokind <> 'f'
                           OR (origin = src AND proconfig IS DISTINCT FROM ARRAY['search_path=pg_catalog'])
                           OR (origin = trial AND proname NOT IN
                               ('inventory_rate_covers','protect_published_inventory_rate')))) THEN
            RAISE EXCEPTION 'Unexpected objects or routine ownership in %', origin;
        END IF;

        FOREACH tbl IN ARRAY expected LOOP
            EXECUTE format('ALTER TABLE %I.%I RENAME TO %I', origin, tbl, prefix || tbl);
            EXECUTE format('ALTER TABLE %I.%I SET SCHEMA %I', origin, prefix || tbl, dest);
            EXECUTE format('REVOKE ALL ON TABLE %I.%I FROM PUBLIC', dest, prefix || tbl);
        END LOOP;

        FOR fn IN SELECT oid, proname FROM pg_proc WHERE pronamespace = origin::regnamespace LOOP
            IF origin = trial THEN
                EXECUTE format('ALTER FUNCTION %s RENAME TO %I', fn.oid::regprocedure, 'trial_' || fn.proname);
            ELSE
                moved := array_append(moved, fn.oid);
            END IF;
            EXECUTE format('ALTER FUNCTION %s SET SCHEMA %I', fn.oid::regprocedure, dest);
            EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', fn.oid::regprocedure);
        END LOOP;
        -- Never cascade. Any other object left behind requires manual review.
        EXECUTE format('DROP SCHEMA %I RESTRICT', origin);
    END LOOP;

    -- All call targets now exist. Only rewrite the generated qualified names
    -- in the original body. CREATE OR REPLACE retains routine identity and ACLs.
    FOR fn IN SELECT oid, prosrc FROM pg_proc WHERE oid = ANY(moved) LOOP
        body := fn.prosrc;
        FOREACH tbl IN ARRAY active_tables LOOP
            body := regexp_replace(body, '\m' || src || '\.' || tbl || '\M',
                replace(format('%I.%I', dest, 'at_tm2_' || tbl), '\', '\\'), 'g');
        END LOOP;
        body := replace(body, src || '.', quote_ident(dest) || '.');
        IF body <> fn.prosrc THEN
            EXECUTE replace(pg_get_functiondef(fn.oid), fn.prosrc, body);
        END IF;
    END LOOP;
    PERFORM set_config('search_path', original_path, true);
END
$migration$;
