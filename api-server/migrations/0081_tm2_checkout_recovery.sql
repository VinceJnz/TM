DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
BEGIN
    EXECUTE replace(replace($ddl$
ALTER TABLE __tm2__.membership_purchases
    ADD COLUMN checkout_session_id text UNIQUE CHECK (length(checkout_session_id)>0),
    ADD COLUMN next_recovery_at timestamptz NOT NULL DEFAULT statement_timestamp()+interval '1 minute';
ALTER TABLE __tm2__.booking_payment_attempts
    ADD COLUMN next_recovery_at timestamptz NOT NULL DEFAULT statement_timestamp()+interval '1 minute';

CREATE INDEX membership_checkout_recovery_due ON __tm2__.membership_purchases (next_recovery_at,id)
    WHERE paid_at IS NULL AND expired_at IS NULL;
CREATE INDEX booking_checkout_recovery_due ON __tm2__.booking_payment_attempts (next_recovery_at,id)
    WHERE paid_at IS NULL AND expired_at IS NULL;

CREATE FUNCTION __tm2__.attach_membership_checkout(requested_purchase bigint, session_id text)
RETURNS boolean LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog
AS $attach$
    UPDATE __tm2__.membership_purchases AS purchase
    SET checkout_session_id=session_id
    WHERE purchase.id=requested_purchase AND purchase.expired_at IS NULL AND length(session_id)>0
      AND (purchase.checkout_session_id IS NULL OR purchase.checkout_session_id=session_id)
      AND (purchase.provider_session_id IS NULL OR purchase.provider_session_id=session_id)
    RETURNING true;
$attach$;

CREATE FUNCTION __tm2__.finalize_verified_membership_checkout(
    requested_purchase bigint, session_id text, received_minor bigint, received_currency text, received_at timestamptz
)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $settle$
DECLARE
    account_id integer;
BEGIN
    SELECT user_id INTO account_id FROM __tm2__.membership_purchases WHERE id=requested_purchase;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    PERFORM 1 FROM __shared__.st_users WHERE id=account_id FOR UPDATE;
    IF NOT COALESCE(__tm2__.attach_membership_checkout(requested_purchase,session_id),false) THEN
        RETURN false;
    END IF;
    IF NOT __tm2__.finalize_membership_purchase(
        requested_purchase,session_id,received_minor,received_currency,received_at
    ) THEN
        -- Abort any tentative attachment when the financial checks fail.
        RAISE EXCEPTION USING ERRCODE='TM201',MESSAGE='Invalid membership payment';
    END IF;
    RETURN true;
EXCEPTION WHEN SQLSTATE 'TM201' THEN
    RETURN false;
END
$settle$;

CREATE FUNCTION __tm2__.expire_verified_membership_checkout(
    requested_purchase bigint, session_id text, provider_expired_at timestamptz
)
RETURNS boolean LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog
AS $expire$
    UPDATE __tm2__.membership_purchases AS purchase
    SET expired_at=provider_expired_at,checkout_session_id=session_id
    WHERE purchase.id=requested_purchase AND purchase.paid_at IS NULL AND purchase.expired_at IS NULL
      AND length(session_id)>0 AND (purchase.checkout_session_id IS NULL OR purchase.checkout_session_id=session_id)
      AND provider_expired_at>=least(purchase.expires_at,purchase.accepted_at+interval '23 hours')
    RETURNING true;
$expire$;

CREATE FUNCTION __tm2__.complete_free_membership_checkout(
    requester integer, requested_cycle bigint, requested_variant bigint, expected_currency text,
    expected_start date, expected_end date, confirmed_at timestamptz
)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $free$
DECLARE
    purchase_id bigint;
BEGIN
    purchase_id := __tm2__.prepare_membership_purchase(
        requester,requested_cycle,requested_variant,0,expected_start,expected_end,confirmed_at);
    IF purchase_id IS NULL THEN
        RETURN false;
    END IF;
    IF NOT __tm2__.finalize_verified_membership_checkout(
        purchase_id,'tm2-no-charge-'||purchase_id::text,0,expected_currency,confirmed_at
    ) THEN
        RAISE EXCEPTION USING ERRCODE='TM202',MESSAGE='Invalid no-charge membership';
    END IF;
    RETURN true;
EXCEPTION WHEN SQLSTATE 'TM202' THEN
    RETURN false;
END
$free$;

CREATE FUNCTION __tm2__.claim_checkout_recovery(for_membership boolean)
RETURNS TABLE (id bigint,started_at timestamptz,expires_at timestamptz,amount_minor bigint,currency text,provider_session_id text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $claim$
BEGIN
    IF for_membership THEN
        RETURN QUERY
        WITH due AS (
            SELECT purchase.id FROM __tm2__.membership_purchases AS purchase
            WHERE purchase.paid_at IS NULL AND purchase.expired_at IS NULL
              AND purchase.next_recovery_at<=statement_timestamp()
            ORDER BY purchase.next_recovery_at,purchase.id LIMIT 1 FOR UPDATE SKIP LOCKED
        )
        UPDATE __tm2__.membership_purchases AS purchase SET next_recovery_at=statement_timestamp()+interval '2 minutes'
        FROM due WHERE purchase.id=due.id
        RETURNING purchase.id,purchase.accepted_at,least(purchase.expires_at,purchase.accepted_at+interval '23 hours'),
            purchase.amount_minor,purchase.currency,COALESCE(purchase.checkout_session_id,'');
    ELSE
        RETURN QUERY
        WITH due AS (
            SELECT attempt.id FROM __tm2__.booking_payment_attempts AS attempt
            WHERE attempt.paid_at IS NULL AND attempt.expired_at IS NULL
              AND attempt.next_recovery_at<=statement_timestamp()
            ORDER BY attempt.next_recovery_at,attempt.id LIMIT 1 FOR UPDATE SKIP LOCKED
        )
        UPDATE __tm2__.booking_payment_attempts AS attempt SET next_recovery_at=statement_timestamp()+interval '2 minutes'
        FROM due WHERE attempt.id=due.id
        RETURNING attempt.id,attempt.started_at,attempt.expires_at,attempt.amount_minor,attempt.currency,
            COALESCE(attempt.provider_session_id,'');
    END IF;
END
$claim$;

-- The reconciler calls this only after exhausting a provider search with no
-- matching session, and after the provider's latest possible checkout expiry.
CREATE FUNCTION __tm2__.close_uncreated_checkout(requested_attempt bigint, for_membership boolean)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $close$
DECLARE
    booking_reference bigint;
BEGIN
    IF for_membership THEN
        UPDATE __tm2__.membership_purchases AS purchase SET expired_at=statement_timestamp()
        WHERE purchase.id=requested_attempt AND purchase.paid_at IS NULL AND purchase.expired_at IS NULL
          AND purchase.checkout_session_id IS NULL
          AND statement_timestamp()>=least(purchase.expires_at,purchase.accepted_at+interval '23 hours')+interval '5 minutes';
        RETURN FOUND;
    END IF;
    SELECT booking_id INTO booking_reference FROM __tm2__.booking_payment_attempts WHERE id=requested_attempt;
    PERFORM 1 FROM __tm2__.bookings WHERE id=booking_reference AND state='held' FOR UPDATE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE __tm2__.booking_payment_attempts AS attempt SET expired_at=statement_timestamp()
    WHERE attempt.id=requested_attempt AND attempt.paid_at IS NULL AND attempt.expired_at IS NULL
      AND attempt.provider_session_id IS NULL AND statement_timestamp()>=attempt.expires_at+interval '5 minutes';
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE __tm2__.bookings SET state='draft',hold_expires_at=NULL,version=version+1 WHERE id=booking_reference;
    RETURN true;
END
$close$;

REVOKE EXECUTE ON FUNCTION __tm2__.attach_membership_checkout(bigint,text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.finalize_verified_membership_checkout(bigint,text,bigint,text,timestamptz) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.expire_verified_membership_checkout(bigint,text,timestamptz) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.complete_free_membership_checkout(integer,bigint,bigint,text,date,date,timestamptz) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.claim_checkout_recovery(boolean) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.close_uncreated_checkout(bigint,boolean) FROM PUBLIC;
$ddl$, '__tm2__', ns), '__shared__', quote_ident(current_schema()));
END
$migration$;
