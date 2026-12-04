-- Run after release-smoke.sql in a disposable release-verification database.
BEGIN;

UPDATE st_users
SET membership_validity = CASE username
    WHEN 'smoke-member' THEN '[2026-10-01,2027-10-01)'::daterange
    WHEN 'other-member' THEN '[2025-10-01,2026-10-01)'::daterange
END
WHERE (username, email) IN (
    ('smoke-member', 'member@example.test'),
    ('other-member', 'other@example.test')
);

WITH membership AS (
    INSERT INTO tm2.products (name, description, visibility, state)
    VALUES ('Annual Club Membership (sample)', 'Twelve months of club membership.', 'authenticated', 'published')
    RETURNING id
), variants AS (
    INSERT INTO tm2.variants (product_id, name, description, data, price_minor, currency, charge_unit, stock_code)
    SELECT membership.id, offer.name, offer.description, '{"duration_months":12}', offer.price_minor,
           'NZD', 'membership_term', offer.stock_code
    FROM membership
    CROSS JOIN (VALUES
        ('Standard annual membership', 'Standard twelve-month membership.', 6000, 'TM2-SAMPLE-MEMBER-ANNUAL'),
        ('Youth annual membership', 'Twelve-month youth membership.', 3000, 'TM2-SAMPLE-YOUTH-ANNUAL')
    ) AS offer(name, description, price_minor, stock_code)
    RETURNING id, product_id, stock_code
)
INSERT INTO tm2.variant_rates (product_id, variant_id, age_group_id, is_member)
SELECT variants.product_id, variants.id, ages.id, status.is_member
FROM variants
JOIN et_user_age_groups AS ages ON variants.stock_code = CASE
    WHEN ages.age <@ '[0,18)'::int4range THEN 'TM2-SAMPLE-YOUTH-ANNUAL'
    WHEN ages.age <@ '[18,151)'::int4range THEN 'TM2-SAMPLE-MEMBER-ANNUAL'
END
CROSS JOIN (VALUES (true), (false)) AS status(is_member);

DO $check$
BEGIN
    IF (SELECT count(*) FROM st_users
        WHERE username IN ('smoke-member', 'other-member')
          AND membership_validity @> DATE '2026-12-04') <> 1 THEN
        RAISE EXCEPTION 'Expected one current and one expired synthetic membership';
    END IF;
    IF (SELECT count(*) FROM tm2.variant_rates AS rate
        JOIN tm2.variants AS variant ON variant.id = rate.variant_id
        WHERE variant.stock_code IN ('TM2-SAMPLE-MEMBER-ANNUAL', 'TM2-SAMPLE-YOUTH-ANNUAL')) <> 12 THEN
        RAISE EXCEPTION 'Expected one sample membership rate per age band and membership status';
    END IF;
END
$check$;

COMMIT;
