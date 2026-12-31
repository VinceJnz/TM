-- Run after release-smoke.sql in a disposable release-verification database.
BEGIN;

INSERT INTO public.at_tm2_membership_cycles (starts_on, ends_on)
VALUES ('2026-10-01', '2027-10-01'), ('2027-10-01', '2028-10-01');

UPDATE st_users
SET membership_validity = CASE username
    WHEN 'smoke-member' THEN '[2026-10-01,2027-10-01)'::daterange
    WHEN 'other-member' THEN '[2025-10-01,2026-10-01)'::daterange
END
WHERE (username, email) IN (
    ('smoke-member', 'member@example.test'),
    ('other-member', 'other@example.test')
);

UPDATE st_users SET membership_validity = daterange(current_date - 30, current_date + 365, '[)')
WHERE username = 'smoke-admin' AND email = 'admin@example.test';

WITH membership AS (
    INSERT INTO public.at_tm2_products (name, description, visibility, state)
    VALUES ('Annual Club Membership (sample)', 'Twelve months of club membership.', 'authenticated', 'published')
    RETURNING id
), variants AS (
    INSERT INTO public.at_tm2_variants (product_id, name, description, data, price_minor, currency, charge_unit, stock_code)
    SELECT membership.id, offer.name, offer.description, '{"duration_months":12}', offer.price_minor,
           'NZD', 'membership_term', offer.stock_code
    FROM membership
    CROSS JOIN (VALUES
        ('Standard annual membership', 'Standard twelve-month membership.', 6000, 'TM2-SAMPLE-MEMBER-ANNUAL'),
        ('Youth annual membership', 'Twelve-month youth membership.', 3000, 'TM2-SAMPLE-YOUTH-ANNUAL')
    ) AS offer(name, description, price_minor, stock_code)
    RETURNING id, product_id, stock_code
)
INSERT INTO public.at_tm2_variant_rates (product_id, variant_id, age_group_id, is_member)
SELECT variants.product_id, variants.id, ages.id, status.is_member
FROM variants
JOIN et_user_age_groups AS ages ON variants.stock_code = CASE
    WHEN ages.age <@ '[0,18)'::int4range THEN 'TM2-SAMPLE-YOUTH-ANNUAL'
    WHEN ages.age <@ '[18,151)'::int4range THEN 'TM2-SAMPLE-MEMBER-ANNUAL'
END
CROSS JOIN (VALUES (true), (false)) AS status(is_member);

DO $check$
DECLARE
    standard_variant bigint;
    current_cycle bigint;
    next_cycle bigint;
BEGIN
    IF (SELECT count(*) FROM st_users
        WHERE username IN ('smoke-member', 'other-member')
          AND membership_validity @> DATE '2026-12-04') <> 1 THEN
        RAISE EXCEPTION 'Expected one current and one expired synthetic membership';
    END IF;
    IF (SELECT count(*) FROM public.at_tm2_variant_rates AS rate
        JOIN public.at_tm2_variants AS variant ON variant.id = rate.variant_id
        WHERE variant.stock_code IN ('TM2-SAMPLE-MEMBER-ANNUAL', 'TM2-SAMPLE-YOUTH-ANNUAL')) <> 12 THEN
        RAISE EXCEPTION 'Expected one sample membership rate per age band and membership status';
    END IF;
    SELECT id INTO STRICT standard_variant FROM public.at_tm2_variants WHERE stock_code = 'TM2-SAMPLE-MEMBER-ANNUAL';
    SELECT id INTO STRICT current_cycle FROM public.at_tm2_membership_cycles WHERE starts_on = '2026-10-01';
    SELECT id INTO STRICT next_cycle FROM public.at_tm2_membership_cycles WHERE starts_on = '2027-10-01';

    IF (SELECT amount_minor FROM public.quote_membership(standard_variant, current_cycle, DATE '2027-07-03'))
        IS DISTINCT FROM 1479 THEN
        RAISE EXCEPTION 'Expected 90 days of a 365-day cycle to cost NZD 14.79';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM public.quote_membership(standard_variant, next_cycle, DATE '2027-07-03')
        WHERE starts_on = '2027-10-01' AND ends_on = '2028-10-01' AND amount_minor = 6000
    ) THEN
        RAISE EXCEPTION 'Expected full-price renewal beginning at next cycle boundary';
    END IF;
    IF EXISTS (SELECT 1 FROM public.quote_membership(standard_variant, current_cycle, DATE '2027-10-01')) THEN
        RAISE EXCEPTION 'Expired cycle remained quotable';
    END IF;
    IF (SELECT count(*) FROM public.membership_offers(1, DATE '2026-12-04')) <> 1 OR NOT EXISTS (
        SELECT 1 FROM public.membership_offers(1, DATE '2026-12-04')
        WHERE cycle_id = next_cycle AND amount_minor = 6000
    ) THEN
        RAISE EXCEPTION 'Paid member should see only the next annual cycle';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM public.membership_offers(2, DATE '2026-12-04')
        WHERE cycle_id = current_cycle AND amount_minor = 4948
    ) THEN
        RAISE EXCEPTION 'Expired member should see the prorated current cycle';
    END IF;
    BEGIN
        UPDATE public.at_tm2_products SET visibility = 'restricted'
        WHERE id = (SELECT product_id FROM public.at_tm2_variants WHERE id = standard_variant);
        IF EXISTS (SELECT 1 FROM public.membership_offers(2, DATE '2026-12-04')) THEN
            RAISE EXCEPTION 'Restricted membership product was exposed';
        END IF;
        RAISE SQLSTATE 'TM001';
    EXCEPTION WHEN SQLSTATE 'TM001' THEN
        NULL;
    END;
    BEGIN
        INSERT INTO public.at_tm2_membership_cycles (starts_on, ends_on) VALUES ('2027-09-30', '2028-09-30');
        RAISE EXCEPTION 'Overlapping cycle was accepted';
    EXCEPTION WHEN exclusion_violation THEN
        NULL;
    END;
END
$check$;

COMMIT;

-- Approved synthetic applicants can exercise each checkout path.
INSERT INTO public.at_tm2_membership_applications(user_id,cycle_id,status,version,decided_by,decided_at)
SELECT u.id,c.id,'approved',2,3-u.id,statement_timestamp()
FROM public.st_users u CROSS JOIN public.at_tm2_membership_cycles c WHERE u.id IN (1,2);

-- Verify ledger transitions without changing the accounts used by browser tests.
DO $purchase_test$
DECLARE
    test_purchase bigint;
    repeated_purchase bigint;
    standard_variant bigint;
    renewal_cycle bigint;
    coverage daterange;
BEGIN
    SELECT id INTO STRICT standard_variant FROM public.at_tm2_variants WHERE stock_code = 'TM2-SAMPLE-MEMBER-ANNUAL';
    SELECT id INTO STRICT renewal_cycle FROM public.at_tm2_membership_cycles WHERE starts_on = '2027-10-01';
    SELECT id INTO test_purchase FROM public.start_membership_checkout(
        1, renewal_cycle, standard_variant, 6000, 'NZD', '2027-10-01', '2028-10-01', '2026-12-04 09:00:00+13'
    );
    IF test_purchase IS NULL THEN
        RAISE EXCEPTION 'Eligible renewal was not prepared';
    END IF;
    SELECT id INTO repeated_purchase FROM public.start_membership_checkout(
        1, renewal_cycle, standard_variant, 6000, 'NZD', '2027-10-01', '2028-10-01', '2026-12-04 09:01:00+13'
    );
    IF repeated_purchase IS DISTINCT FROM test_purchase THEN
        RAISE EXCEPTION 'Checkout retry did not reuse the frozen purchase';
    END IF;
    IF public.prepare_membership_purchase(
        1, renewal_cycle, standard_variant, 6000, '2027-10-01', '2028-10-01', '2026-12-04 09:01:00+13'
    ) IS NOT NULL THEN
        RAISE EXCEPTION 'Duplicate purchase for the same cycle was accepted';
    END IF;
    IF public.finalize_membership_purchase(test_purchase, 'test-session', 5999, 'nzd', '2026-12-04 09:02:00+13')
        OR public.finalize_membership_purchase(test_purchase, 'test-session', 6000, 'nzd', '2026-12-05 00:00:00+13') THEN
        RAISE EXCEPTION 'Mismatched or expired payment was accepted';
    END IF;
    IF NOT public.finalize_membership_purchase(test_purchase, 'test-session', 6000, 'nzd', '2026-12-04 09:02:00+13') THEN
        RAISE EXCEPTION 'Matching payment did not finalize';
    END IF;
    IF NOT public.finalize_membership_purchase(test_purchase, 'test-session', 6000, 'nzd', '2026-12-04 09:02:00+13') THEN
        RAISE EXCEPTION 'Repeated payment was not recognized';
    END IF;
    SELECT membership_validity INTO coverage FROM st_users WHERE id = 1;
    IF coverage IS DISTINCT FROM '[2026-10-01,2028-10-01)'::daterange
        OR (SELECT count(*) FROM public.at_tm2_membership_terms WHERE purchase_id = test_purchase) <> 1 THEN
        RAISE EXCEPTION 'Expected exactly one paid term and contiguous coverage';
    END IF;
    IF EXISTS (SELECT 1 FROM public.start_membership_checkout(
        2, renewal_cycle, standard_variant, 6000, 'USD', '2027-10-01', '2028-10-01', '2026-12-04 09:00:00+13'
    )) THEN
        RAISE EXCEPTION 'Stale currency was accepted';
    END IF;
    SELECT id INTO STRICT test_purchase FROM public.start_membership_checkout(
        2, renewal_cycle, standard_variant, 6000, 'NZD', '2027-10-01', '2028-10-01', '2026-12-04 09:00:00+13'
    );
    IF public.expire_membership_checkout(test_purchase, '2026-12-05 00:00:00+13') IS DISTINCT FROM true THEN
        RAISE EXCEPTION 'Verified expiry did not release the purchase';
    END IF;
    SELECT id INTO STRICT repeated_purchase FROM public.start_membership_checkout(
        2, renewal_cycle, standard_variant, 6000, 'NZD', '2027-10-01', '2028-10-01', '2026-12-05 09:00:00+13'
    );
    IF repeated_purchase = test_purchase THEN
        RAISE EXCEPTION 'Checkout reused an expired purchase';
    END IF;
    RAISE SQLSTATE 'TM002';
EXCEPTION WHEN SQLSTATE 'TM002' THEN
    NULL;
END
$purchase_test$;

-- Synthetic deposit awaiting administrator confirmation in the browser test.
DO $manual_fixture$
DECLARE
    product_id bigint;
    variant_id bigint;
    current_cycle bigint;
    purchase_id bigint;
BEGIN
    INSERT INTO public.at_tm2_products (name,visibility,state) VALUES ('Manual sample membership','authenticated','published')
    RETURNING id INTO product_id;
    INSERT INTO public.at_tm2_variants (product_id,name,price_minor,currency,charge_unit,stock_code)
    VALUES (product_id,'Sample term',25,'NZD','membership_term','TM2-SAMPLE-MANUAL')
    RETURNING id INTO variant_id;
    INSERT INTO public.at_tm2_variant_rates (product_id,variant_id,age_group_id,is_member)
    SELECT product_id,variant_id,id,false FROM et_user_age_groups WHERE lower(age_group)='adult';
    SELECT id INTO STRICT current_cycle FROM public.at_tm2_membership_cycles WHERE starts_on='2026-10-01';
    SELECT public.start_manual_membership_payment(2,current_cycle,variant_id,21,'2026-12-04','2027-10-01','2026-12-04 09:00:00+13')
    INTO purchase_id;
    IF purchase_id IS NULL THEN
        RAISE EXCEPTION 'Could not prepare synthetic manual membership';
    END IF;
END
$manual_fixture$;
