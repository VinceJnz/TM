DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
    shared text := quote_ident(current_schema());
BEGIN
    EXECUTE replace(replace($ddl$
CREATE TABLE __tm2__.booking_payment_attempts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    booking_id bigint NOT NULL REFERENCES __tm2__.bookings(id),
    owner_id integer NOT NULL REFERENCES __shared__.st_users(id),
    checkout_email text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    started_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > started_at),
    provider_session_id text UNIQUE,
    paid_at timestamptz,
    expired_at timestamptz,
    CHECK (paid_at IS NULL OR provider_session_id IS NOT NULL),
    CHECK (paid_at IS NULL OR expired_at IS NULL)
);
CREATE UNIQUE INDEX booking_payment_one_current_attempt
    ON __tm2__.booking_payment_attempts (booking_id) WHERE expired_at IS NULL;

CREATE FUNCTION __tm2__.prepare_booking_checkout(
    requested_booking bigint, requested_owner integer, expected_total bigint, expected_currency text,
    requested_at timestamptz
)
RETURNS TABLE (
    result text, payment_attempt_id bigint, amount_minor bigint, currency text,
    checkout_email text, checkout_expires_at timestamptz
)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $prepare$
DECLARE
    booking_record __tm2__.bookings%ROWTYPE;
    payment_attempt __tm2__.booking_payment_attempts%ROWTYPE;
    hold_result text;
    total numeric;
    used_currency text;
    currency_count integer;
    email text;
    hold_until timestamptz;
BEGIN
    SELECT * INTO booking_record FROM __tm2__.bookings
    WHERE id = requested_booking AND owner_user_id = requested_owner FOR UPDATE;
    IF NOT FOUND THEN
        result := 'missing';
        RETURN NEXT;
        RETURN;
    END IF;
    IF booking_record.state = 'held' THEN
        SELECT * INTO payment_attempt FROM __tm2__.booking_payment_attempts AS attempt
        WHERE attempt.booking_id = requested_booking AND attempt.expired_at IS NULL AND attempt.paid_at IS NULL;
        IF NOT FOUND OR payment_attempt.expires_at <= requested_at THEN
            result := 'unavailable';
        ELSIF payment_attempt.amount_minor IS DISTINCT FROM expected_total
                OR payment_attempt.currency IS DISTINCT FROM expected_currency THEN
            result := 'quote_changed';
        ELSE
            result := 'checkout';
            payment_attempt_id := payment_attempt.id;
            amount_minor := payment_attempt.amount_minor;
            currency := payment_attempt.currency;
            checkout_email := payment_attempt.checkout_email;
            checkout_expires_at := payment_attempt.expires_at;
        END IF;
        RETURN NEXT;
        RETURN;
    END IF;
    IF booking_record.state <> 'draft' THEN
        result := 'unavailable';
        RETURN NEXT;
        RETURN;
    END IF;
    SELECT sum(line.unit_price_minor::numeric * line.quantity * line.charged_units), min(line.currency), count(DISTINCT line.currency)
    INTO total, used_currency, currency_count
    FROM __tm2__.booking_lines AS line WHERE line.booking_id = requested_booking;
    IF currency_count <> 1 OR used_currency <> 'NZD' OR total IS DISTINCT FROM expected_total
        OR used_currency IS DISTINCT FROM expected_currency THEN
        result := 'quote_changed';
        RETURN NEXT;
        RETURN;
    END IF;
    IF booking_record.event_id IS NULL AND EXISTS (
        SELECT 1 FROM __tm2__.booking_lines AS line
        WHERE line.booking_id = requested_booking AND NOT EXISTS (
            SELECT 1 FROM __tm2__.direct_booking_offers(requested_owner, line.start_date) AS offer
            WHERE offer.id = line.variant_id AND offer.price_minor = line.unit_price_minor
              AND offer.currency = line.currency
        )
    ) THEN
        result := 'quote_changed';
        RETURN NEXT;
        RETURN;
    END IF;
    hold_until := requested_at + INTERVAL '45 minutes';
    hold_result := __tm2__.claim_booking_stock(requested_booking, requested_owner, hold_until);
    IF hold_result <> 'held' THEN
        result := hold_result;
        RETURN NEXT;
        RETURN;
    END IF;
    amount_minor := total::bigint;
    currency := used_currency;
    IF amount_minor = 0 THEN
        UPDATE __tm2__.bookings SET state = 'confirmed', hold_expires_at = NULL, version = version + 1
        WHERE id = requested_booking;
        result := 'confirmed';
    ELSE
        SELECT account.email INTO email FROM __shared__.st_users AS account WHERE account.id = requested_owner;
        INSERT INTO __tm2__.booking_payment_attempts AS attempt
            (booking_id, owner_id, checkout_email, amount_minor, currency, started_at, expires_at)
        VALUES (requested_booking, requested_owner, COALESCE(email,''), amount_minor, used_currency, requested_at, hold_until)
        RETURNING attempt.id, attempt.checkout_email, attempt.expires_at
        INTO payment_attempt_id, checkout_email, checkout_expires_at;
        result := 'checkout';
    END IF;
    RETURN NEXT;
END
$prepare$;

CREATE FUNCTION __tm2__.attach_booking_checkout(requested_attempt bigint, session_id text)
RETURNS boolean
LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog
AS $attach$
    UPDATE __tm2__.booking_payment_attempts AS attempt
    SET provider_session_id = session_id
    WHERE attempt.id = requested_attempt AND attempt.expired_at IS NULL
      AND (attempt.provider_session_id IS NULL OR attempt.provider_session_id = session_id)
    RETURNING true;
$attach$;

CREATE FUNCTION __tm2__.settle_booking_checkout(
    requested_attempt bigint, session_id text, received_total bigint, received_currency text, received_at timestamptz
)
RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $settle$
DECLARE
    booking_reference bigint;
    booking_state text;
    payment_attempt __tm2__.booking_payment_attempts%ROWTYPE;
BEGIN
    SELECT booking_id INTO booking_reference FROM __tm2__.booking_payment_attempts WHERE id = requested_attempt;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    SELECT state INTO booking_state FROM __tm2__.bookings WHERE id = booking_reference FOR UPDATE;
    SELECT * INTO payment_attempt FROM __tm2__.booking_payment_attempts WHERE id = requested_attempt FOR UPDATE;
    IF payment_attempt.expired_at IS NOT NULL
        OR NULLIF(btrim(session_id), '') IS NULL OR received_at IS NULL OR NOT isfinite(received_at)
        OR payment_attempt.amount_minor IS DISTINCT FROM received_total
        OR payment_attempt.currency IS DISTINCT FROM upper(received_currency)
        OR (payment_attempt.provider_session_id IS NOT NULL AND payment_attempt.provider_session_id <> session_id) THEN
        RETURN false;
    END IF;
    IF payment_attempt.paid_at IS NOT NULL THEN
        RETURN payment_attempt.provider_session_id = session_id;
    END IF;
    IF booking_state <> 'held' OR received_at < payment_attempt.started_at OR received_at >= payment_attempt.expires_at THEN
        RETURN false;
    END IF;
    INSERT INTO __tm2__.payments (booking_id, provider, provider_reference, amount_minor, currency, received_at)
    VALUES (booking_reference, 'stripe', session_id, received_total, payment_attempt.currency, received_at);
    UPDATE __tm2__.booking_payment_attempts SET paid_at = received_at, provider_session_id = session_id
    WHERE id = requested_attempt;
    UPDATE __tm2__.bookings SET state = 'confirmed', hold_expires_at = NULL, version = version + 1
    WHERE id = booking_reference;
    RETURN true;
END
$settle$;

CREATE FUNCTION __tm2__.expire_booking_checkout(requested_attempt bigint, session_id text, expired_when timestamptz)
RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $expire$
DECLARE
    booking_reference bigint;
    payment_attempt __tm2__.booking_payment_attempts%ROWTYPE;
BEGIN
    SELECT booking_id INTO booking_reference FROM __tm2__.booking_payment_attempts WHERE id = requested_attempt;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    PERFORM 1 FROM __tm2__.bookings WHERE id = booking_reference AND state = 'held' FOR UPDATE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    SELECT * INTO payment_attempt FROM __tm2__.booking_payment_attempts WHERE id = requested_attempt FOR UPDATE;
    IF payment_attempt.paid_at IS NOT NULL OR payment_attempt.expired_at IS NOT NULL
        OR expired_when IS NULL OR NOT isfinite(expired_when) OR expired_when < payment_attempt.expires_at
        OR (payment_attempt.provider_session_id IS NOT NULL AND payment_attempt.provider_session_id <> session_id) THEN
        RETURN false;
    END IF;
    UPDATE __tm2__.booking_payment_attempts SET expired_at = expired_when, provider_session_id = session_id
    WHERE id = requested_attempt;
    UPDATE __tm2__.bookings SET state = 'draft', hold_expires_at = NULL, version = version + 1
    WHERE id = booking_reference;
    RETURN true;
END
$expire$;

REVOKE EXECUTE ON FUNCTION __tm2__.prepare_booking_checkout(bigint,integer,bigint,text,timestamptz) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.attach_booking_checkout(bigint,text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.settle_booking_checkout(bigint,text,bigint,text,timestamptz) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.expire_booking_checkout(bigint,text,timestamptz) FROM PUBLIC;
$ddl$, '__tm2__', ns), '__shared__', shared);
END
$migration$;
