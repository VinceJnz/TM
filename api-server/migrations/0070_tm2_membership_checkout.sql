DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
    shared text := quote_ident(current_schema());
BEGIN
    EXECUTE replace(replace($ddl$
ALTER TABLE __tm2__.membership_purchases ADD COLUMN checkout_email text NOT NULL DEFAULT '';

CREATE FUNCTION __tm2__.start_membership_checkout(
    account_id integer, requested_cycle bigint, requested_variant bigint,
    expected_amount bigint, expected_currency text, expected_start date, expected_end date, requested_at timestamptz
)
RETURNS TABLE (
    id bigint, product_name text, variant_name text, amount_minor bigint,
    currency text, checkout_expires_at timestamptz, checkout_email text
)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $start$
DECLARE
    purchase_id bigint;
    account_email text;
    local_day date := (requested_at AT TIME ZONE 'Pacific/Auckland')::date;
    quote_expires_at timestamptz := (local_day + 1)::timestamp AT TIME ZONE 'Pacific/Auckland';
BEGIN
    SELECT email INTO account_email FROM __shared__.st_users WHERE st_users.id = account_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    SELECT purchase.id INTO purchase_id
    FROM __tm2__.membership_purchases AS purchase
    WHERE purchase.user_id = account_id AND purchase.cycle_id = requested_cycle
      AND purchase.variant_id = requested_variant AND purchase.amount_minor = expected_amount
      AND purchase.currency = expected_currency
      AND purchase.valid_dates = daterange(expected_start, expected_end, '[)')
      AND purchase.expired_at IS NULL AND purchase.paid_at IS NULL
      AND requested_at < purchase.expires_at;
    IF purchase_id IS NULL THEN
        IF quote_expires_at <= requested_at + INTERVAL '31 minutes' THEN
            RETURN;
        END IF;
        INSERT INTO __tm2__.membership_purchases AS purchase
            (user_id, cycle_id, variant_id, product_name, variant_name, valid_dates,
             full_price_minor, amount_minor, currency, accepted_at, expires_at, checkout_email)
        SELECT account_id, offer.cycle_id, offer.variant_id, offer.product_name, offer.variant_name,
               daterange(offer.starts_on, offer.ends_on, '[)'), offer.full_price_minor,
               offer.amount_minor, offer.currency, requested_at,
               quote_expires_at, COALESCE(account_email, '')
        FROM __tm2__.membership_offers(account_id, local_day) AS offer
        WHERE offer.cycle_id = requested_cycle AND offer.variant_id = requested_variant
          AND offer.amount_minor = expected_amount AND offer.currency = expected_currency
          AND offer.starts_on = expected_start AND offer.ends_on = expected_end
        ON CONFLICT DO NOTHING
        RETURNING purchase.id INTO purchase_id;
    END IF;
    RETURN QUERY SELECT purchase.id, purchase.product_name, purchase.variant_name, purchase.amount_minor,
        purchase.currency, least(purchase.expires_at, purchase.accepted_at + INTERVAL '23 hours'), purchase.checkout_email
    FROM __tm2__.membership_purchases AS purchase WHERE purchase.id = purchase_id;
END
$start$;

CREATE FUNCTION __tm2__.expire_membership_checkout(purchase_id bigint, provider_expired_at timestamptz)
RETURNS boolean
LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog
AS $expire$
    UPDATE __tm2__.membership_purchases AS purchase
    SET expired_at = provider_expired_at
    WHERE purchase.id = purchase_id AND purchase.paid_at IS NULL AND purchase.expired_at IS NULL
      AND provider_expired_at >= least(purchase.expires_at, purchase.accepted_at + INTERVAL '23 hours')
    RETURNING true;
$expire$;

ALTER FUNCTION __tm2__.finalize_membership_purchase(bigint,text,bigint,text,timestamptz) SECURITY DEFINER;
REVOKE EXECUTE ON FUNCTION __tm2__.start_membership_checkout(integer,bigint,bigint,bigint,text,date,date,timestamptz) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.expire_membership_checkout(bigint,timestamptz) FROM PUBLIC;
$ddl$, '__tm2__', ns), '__shared__', shared);
END
$migration$;

INSERT INTO st_group_resource (group_id, resource_id, access_level_id, access_scope_id)
SELECT groups.id, resource.id, method.id, scope.id
FROM st_group AS groups
CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method
CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('user', 'admin', 'sysadmin')
  AND lower(resource.name) = 'tm2membershipoffers'
  AND lower(method.name) = 'post'
  AND lower(scope.name) = 'own'
ON CONFLICT DO NOTHING;
