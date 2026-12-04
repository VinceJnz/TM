DO $migration$
DECLARE
    tm2_namespace text := CASE current_schema()
        WHEN 'public' THEN 'tm2'
        ELSE 'tm2_' || md5(current_schema())
    END;
    shared_namespace text := current_schema();
BEGIN
    EXECUTE replace(replace($ddl$
CREATE TABLE __tm2__.membership_purchases (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id integer NOT NULL REFERENCES __shared__.st_users(id),
    cycle_id bigint NOT NULL REFERENCES __tm2__.membership_cycles(id),
    variant_id bigint NOT NULL REFERENCES __tm2__.variants(id),
    product_name text NOT NULL,
    variant_name text NOT NULL,
    valid_dates daterange NOT NULL,
    full_price_minor bigint NOT NULL CHECK (full_price_minor >= 0),
    amount_minor bigint NOT NULL CHECK (amount_minor BETWEEN 0 AND full_price_minor),
    currency text NOT NULL,
    accepted_at timestamptz NOT NULL CHECK (isfinite(accepted_at)),
    expires_at timestamptz NOT NULL CHECK (expires_at > accepted_at),
    expired_at timestamptz,
    paid_at timestamptz,
    provider_session_id text UNIQUE,
    UNIQUE (id, user_id),
    CHECK ((paid_at IS NULL) = (provider_session_id IS NULL)),
    CHECK (expired_at IS NULL OR paid_at IS NULL)
);

CREATE UNIQUE INDEX membership_purchases_open_cycle
    ON __tm2__.membership_purchases (user_id, cycle_id) WHERE expired_at IS NULL;

ALTER TABLE __tm2__.membership_terms ADD COLUMN purchase_id bigint UNIQUE;
ALTER TABLE __tm2__.membership_terms ADD FOREIGN KEY (purchase_id, user_id)
    REFERENCES __tm2__.membership_purchases (id, user_id);

-- Recompute the offer under the account lock when the buyer accepts the quote.
CREATE FUNCTION __tm2__.prepare_membership_purchase(
    account_id integer, requested_cycle bigint, requested_variant bigint,
    expected_amount bigint, expected_start date, expected_end date, accepted_at timestamptz
)
RETURNS bigint
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $prepare$
DECLARE
    local_day date := (accepted_at AT TIME ZONE 'Pacific/Auckland')::date;
    purchase_id bigint;
BEGIN
    PERFORM 1 FROM __shared__.st_users WHERE id = account_id FOR UPDATE;
    INSERT INTO __tm2__.membership_purchases
        (user_id, cycle_id, variant_id, product_name, variant_name, valid_dates,
         full_price_minor, amount_minor, currency, accepted_at, expires_at)
    SELECT account_id, offer.cycle_id, offer.variant_id, offer.product_name, offer.variant_name,
           daterange(offer.starts_on, offer.ends_on, '[)'), offer.full_price_minor,
           offer.amount_minor, offer.currency, accepted_at,
           (local_day + 1)::timestamp AT TIME ZONE 'Pacific/Auckland'
    FROM __tm2__.membership_offers(account_id, local_day) AS offer
    WHERE offer.cycle_id = requested_cycle AND offer.variant_id = requested_variant
      AND offer.amount_minor = expected_amount AND offer.starts_on = expected_start AND offer.ends_on = expected_end
    ON CONFLICT (user_id, cycle_id) WHERE expired_at IS NULL DO NOTHING
    RETURNING id INTO purchase_id;
    RETURN purchase_id;
END
$prepare$;

-- Only a verified provider result may enter this transaction.
CREATE FUNCTION __tm2__.finalize_membership_purchase(
    purchase_id bigint, session_id text, received_minor bigint, received_currency text, received_at timestamptz
)
RETURNS boolean
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $finalize$
DECLARE
    purchase __tm2__.membership_purchases%ROWTYPE;
    account_id integer;
    existing_coverage daterange;
    member_status integer;
BEGIN
    SELECT user_id INTO account_id FROM __tm2__.membership_purchases WHERE id = purchase_id;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    SELECT membership_validity INTO existing_coverage
    FROM __shared__.st_users WHERE id = account_id FOR UPDATE;
    SELECT * INTO purchase FROM __tm2__.membership_purchases WHERE id = purchase_id FOR UPDATE;
    IF NOT FOUND OR purchase.expired_at IS NOT NULL
        OR received_at IS NULL OR NOT isfinite(received_at)
        OR NULLIF(btrim(session_id), '') IS NULL
        OR purchase.amount_minor IS DISTINCT FROM received_minor
        OR purchase.currency IS DISTINCT FROM upper(received_currency) THEN
        RETURN false;
    END IF;
    IF purchase.paid_at IS NOT NULL THEN
        RETURN purchase.provider_session_id = session_id;
    END IF;
    IF received_at < purchase.accepted_at OR received_at >= purchase.expires_at THEN
        RETURN false;
    END IF;

    SELECT id INTO STRICT member_status FROM __shared__.et_member_status WHERE lower(status) = 'member';
    INSERT INTO __tm2__.membership_terms (user_id, valid_dates, purchase_id)
    VALUES (purchase.user_id, purchase.valid_dates, purchase.id);

    UPDATE __shared__.st_users
    SET member_status_id = member_status,
        membership_validity = CASE
            WHEN existing_coverage && purchase.valid_dates OR existing_coverage -|- purchase.valid_dates
                THEN existing_coverage + purchase.valid_dates
            WHEN existing_coverage IS NULL
                OR upper(existing_coverage) <= (received_at AT TIME ZONE 'Pacific/Auckland')::date
                THEN purchase.valid_dates
            ELSE existing_coverage
        END
    WHERE id = purchase.user_id;
    UPDATE __tm2__.membership_purchases
    SET paid_at = received_at, provider_session_id = session_id
    WHERE id = purchase.id;
    RETURN true;
END
$finalize$;

REVOKE EXECUTE ON FUNCTION __tm2__.prepare_membership_purchase(integer,bigint,bigint,bigint,date,date,timestamptz) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.finalize_membership_purchase(bigint,text,bigint,text,timestamptz) FROM PUBLIC;
$ddl$, '__tm2__', quote_ident(tm2_namespace)), '__shared__', quote_ident(shared_namespace));
END
$migration$;
