DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
BEGIN
    EXECUTE replace($ddl$
CREATE TABLE __tm2__.event_cancellation_exceptions (
    participant_id bigint PRIMARY KEY REFERENCES __tm2__.participant_cancellations(participant_id),
    approved_by integer NOT NULL REFERENCES st_users(id),
    approved_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 1000),
    original_penalty_minor bigint NOT NULL CHECK (original_penalty_minor >= 0),
    agreed_penalty_minor bigint NOT NULL CHECK (agreed_penalty_minor >= 0 AND agreed_penalty_minor < original_penalty_minor)
);

ALTER TABLE __tm2__.refunds ADD COLUMN next_attempt_at timestamptz NOT NULL DEFAULT statement_timestamp();
CREATE INDEX refunds_recovery_due ON __tm2__.refunds (next_attempt_at,id)
    WHERE state IN ('pending','submitted');

CREATE FUNCTION __tm2__.participant_cancellation_penalty(
    participant_total bigint, event_start timestamptz, cutoff timestamptz, penalty_bps integer
)
RETURNS bigint LANGUAGE sql STABLE
SET search_path = pg_catalog
AS $penalty$
    SELECT CASE
        WHEN statement_timestamp() >= event_start THEN participant_total
        WHEN statement_timestamp() >= cutoff THEN round(participant_total::numeric * penalty_bps / 10000)::bigint
        ELSE 0
    END;
$penalty$;

CREATE FUNCTION __tm2__.event_booking_cancellation_details(requested_booking bigint, actor integer)
RETURNS TABLE (
    id bigint, display_name text, start_date date, end_date date, paid_minor bigint, penalty_minor bigint,
    currency text, cancelled_at timestamptz, refund_minor bigint, refund_state text
)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $details$
    SELECT person.id,person.display_name,totals.start_date,totals.end_date,
        COALESCE(cancellation.paid_minor, totals.paid_minor),
        COALESCE(cancellation.penalty_minor,__tm2__.participant_cancellation_penalty(
            totals.paid_minor,event.starts_at,booking.cancellation_cutoff_at,booking.cancellation_penalty_bps)),
        totals.currency,person.cancelled_at,COALESCE(refund.amount_minor,0),COALESCE(refund.state,'')
    FROM __tm2__.bookings AS booking
    JOIN __tm2__.events AS event ON event.id=booking.event_id
    JOIN __tm2__.participants AS person ON person.booking_id=booking.id
    CROSS JOIN LATERAL (
        SELECT min(line.start_date) AS start_date,max(line.end_date) AS end_date,
            sum(line.unit_price_minor::numeric*line.charged_units*line.quantity)::bigint AS paid_minor,min(line.currency) AS currency
        FROM __tm2__.booking_lines AS line WHERE line.participant_id=person.id
    ) AS totals
    LEFT JOIN __tm2__.participant_cancellations AS cancellation ON cancellation.participant_id=person.id
    LEFT JOIN __tm2__.refunds AS refund ON refund.participant_id=person.id
    WHERE booking.id=requested_booking AND booking.owner_user_id=actor
      AND booking.state IN ('confirmed','cancelled') AND totals.paid_minor IS NOT NULL
    ORDER BY person.id;
$details$;

CREATE FUNCTION __tm2__.committee_cancellation_candidates(actor integer)
RETURNS TABLE (
    id bigint, booking_id bigint, event_name text, display_name text, paid_minor bigint, penalty_minor bigint,
    currency text, cancelled_at timestamptz, exception_applied boolean
)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $candidates$
    SELECT person.id,booking.id,event.name,person.display_name,totals.paid_minor,
        COALESCE(cancellation.penalty_minor,totals.paid_minor),totals.currency,person.cancelled_at,approved.participant_id IS NOT NULL
    FROM __tm2__.events AS event
    JOIN __tm2__.bookings AS booking ON booking.event_id=event.id
    JOIN __tm2__.participants AS person ON person.booking_id=booking.id
    CROSS JOIN LATERAL (
        SELECT sum(line.unit_price_minor::numeric*line.charged_units*line.quantity)::bigint AS paid_minor,min(line.currency) AS currency
        FROM __tm2__.booking_lines AS line WHERE line.participant_id=person.id
    ) AS totals
    LEFT JOIN __tm2__.participant_cancellations AS cancellation ON cancellation.participant_id=person.id
    LEFT JOIN __tm2__.event_cancellation_exceptions AS approved ON approved.participant_id=person.id
    WHERE statement_timestamp()>=event.starts_at AND __tm2__.event_response_committee(event.committee_group_id,actor)
      AND (person.cancelled_at IS NULL OR person.cancelled_at>=event.starts_at)
      AND booking.state IN ('confirmed','cancelled') AND totals.paid_minor>0;
$candidates$;

CREATE FUNCTION __tm2__.cancel_event_participant(
    requested_booking bigint, requested_participant bigint, actor integer, confirmed_penalty bigint,
    agreed_penalty bigint, exception_reason text
)
RETURNS text LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $cancel$
DECLARE
    booking_record __tm2__.bookings%ROWTYPE;
    event_record __tm2__.events%ROWTYPE;
    person __tm2__.participants%ROWTYPE;
    cancellation __tm2__.participant_cancellations%ROWTYPE;
    existing_exception __tm2__.event_cancellation_exceptions%ROWTYPE;
    payment __tm2__.payments%ROWTYPE;
    total bigint;
    penalty bigint;
    used_currency text;
    due bigint;
    cancellation_time timestamptz := statement_timestamp();
BEGIN
    SELECT * INTO booking_record FROM __tm2__.bookings WHERE id=requested_booking AND event_id IS NOT NULL FOR UPDATE;
    IF NOT FOUND OR (agreed_penalty IS NULL AND booking_record.owner_user_id<>actor) THEN
        RETURN 'missing';
    END IF;
    SELECT * INTO event_record FROM __tm2__.events WHERE id=booking_record.event_id FOR SHARE;
    IF agreed_penalty IS NOT NULL AND NOT __tm2__.event_response_committee(event_record.committee_group_id,actor) THEN
        RETURN 'missing';
    END IF;
    SELECT * INTO person FROM __tm2__.participants WHERE id=requested_participant AND booking_id=requested_booking;
    IF NOT FOUND THEN
        RETURN 'missing';
    END IF;
    IF booking_record.state NOT IN ('confirmed','cancelled') THEN
        RETURN 'unavailable';
    END IF;
    SELECT * INTO cancellation FROM __tm2__.participant_cancellations WHERE participant_id=person.id;
    IF FOUND AND agreed_penalty IS NULL THEN
        RETURN 'cancelled';
    END IF;
    IF agreed_penalty IS NOT NULL THEN
        IF cancellation_time<event_record.starts_at OR cancellation.cancelled_at<event_record.starts_at
           OR COALESCE(length(btrim(exception_reason)),0) NOT BETWEEN 1 AND 1000 THEN
            RETURN 'unavailable';
        END IF;
        SELECT * INTO existing_exception FROM __tm2__.event_cancellation_exceptions WHERE participant_id=person.id;
        IF FOUND THEN
            RETURN CASE WHEN existing_exception.agreed_penalty_minor=agreed_penalty
                AND existing_exception.reason=btrim(exception_reason) THEN 'cancelled' ELSE 'exception_set' END;
        END IF;
    END IF;

    SELECT sum(line.unit_price_minor::numeric*line.quantity*line.charged_units)::bigint,min(line.currency)
        INTO total,used_currency FROM __tm2__.booking_lines AS line WHERE line.participant_id=person.id;
    IF total IS NULL THEN
        RETURN 'unavailable';
    END IF;
    penalty := __tm2__.participant_cancellation_penalty(
        total,event_record.starts_at,booking_record.cancellation_cutoff_at,booking_record.cancellation_penalty_bps);
    IF confirmed_penalty IS DISTINCT FROM penalty THEN
        RETURN 'penalty_changed';
    END IF;
    IF agreed_penalty IS NOT NULL AND (agreed_penalty<0 OR agreed_penalty>=penalty) THEN
        RETURN 'invalid_exception';
    END IF;
    due := total-COALESCE(agreed_penalty,penalty);
    IF due>0 THEN
        SELECT * INTO payment FROM __tm2__.payments
        WHERE booking_id=requested_booking AND provider='stripe' AND currency=used_currency;
        IF NOT FOUND OR due+(SELECT COALESCE(sum(amount_minor),0) FROM __tm2__.refunds WHERE payment_id=payment.id)>payment.amount_minor THEN
            RETURN 'payment_unavailable';
        END IF;
    END IF;
    IF cancellation.participant_id IS NULL THEN
        INSERT INTO __tm2__.participant_cancellations
            (participant_id,booking_id,cancelled_by,cancelled_at,paid_minor,penalty_minor,currency)
        VALUES (person.id,booking_record.id,actor,cancellation_time,total,penalty,used_currency);
        UPDATE __tm2__.participants SET cancelled_at=cancellation_time WHERE id=person.id;
        IF NOT EXISTS (
            SELECT 1 FROM __tm2__.participants WHERE booking_id=requested_booking AND cancelled_at IS NULL
        ) THEN
            UPDATE __tm2__.bookings SET state='cancelled',version=version+1 WHERE id=requested_booking;
        END IF;
    END IF;
    IF agreed_penalty IS NOT NULL THEN
        INSERT INTO __tm2__.event_cancellation_exceptions
            (participant_id,approved_by,reason,original_penalty_minor,agreed_penalty_minor)
        VALUES (person.id,actor,btrim(exception_reason),penalty,agreed_penalty);
        UPDATE __tm2__.participant_cancellations SET penalty_minor=agreed_penalty WHERE participant_id=person.id;
    END IF;
    IF due>0 THEN
        INSERT INTO __tm2__.refunds
            (booking_id,participant_id,payment_id,currency,amount_minor,idempotency_key)
        VALUES (booking_record.id,person.id,payment.id,used_currency,due,'tm2-refund-'||gen_random_uuid()::text);
    END IF;
    RETURN 'cancelled';
END
$cancel$;

CREATE FUNCTION __tm2__.claim_cancellation_refund()
RETURNS TABLE (
    id bigint, session_id text, amount_minor bigint, currency text, idempotency_key text,
    provider_reference text, created_at timestamptz
)
LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog
AS $claim$
    WITH due AS (
        SELECT refund.id FROM __tm2__.refunds AS refund
        WHERE refund.state IN ('pending','submitted') AND refund.next_attempt_at<=statement_timestamp()
        ORDER BY refund.next_attempt_at,refund.id LIMIT 1 FOR UPDATE SKIP LOCKED
    )
    UPDATE __tm2__.refunds AS refund SET next_attempt_at=statement_timestamp()+interval '2 minutes'
    FROM due,__tm2__.payments AS payment WHERE refund.id=due.id AND payment.id=refund.payment_id
    RETURNING refund.id,payment.provider_reference,refund.amount_minor,refund.currency,refund.idempotency_key,
        COALESCE(refund.provider_reference,''),refund.created_at;
$claim$;

CREATE FUNCTION __tm2__.record_cancellation_refund(requested_refund bigint, provider_id text, provider_state text)
RETURNS boolean LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog
AS $record$
    UPDATE __tm2__.refunds AS refund SET provider_reference=provider_id,state=provider_state,
        next_attempt_at=statement_timestamp()+interval '5 minutes'
    WHERE refund.id=requested_refund AND refund.state IN ('pending','submitted')
      AND (refund.provider_reference IS NULL OR refund.provider_reference=provider_id)
      AND length(provider_id)>0 AND provider_state IN ('submitted','succeeded','failed')
    RETURNING true;
$record$;

REVOKE EXECUTE ON FUNCTION __tm2__.participant_cancellation_penalty(bigint,timestamptz,timestamptz,integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.event_booking_cancellation_details(bigint,integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.committee_cancellation_candidates(integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.cancel_event_participant(bigint,bigint,integer,bigint,bigint,text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.claim_cancellation_refund() FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.record_cancellation_refund(bigint,text,text) FROM PUBLIC;
$ddl$, '__tm2__', ns);
END
$migration$;

INSERT INTO et_resource (name)
SELECT 'tm2CancellationExceptions'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name)='tm2cancellationexceptions');

INSERT INTO st_group_resource (group_id,resource_id,access_level_id,access_scope_id)
SELECT groups.id,resource.id,method.id,scope.id
FROM st_group AS groups CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('user','admin','sysadmin') AND lower(resource.name)='tm2cancellationexceptions'
  AND lower(method.name) IN ('get','post') AND lower(scope.name)='own'
ON CONFLICT DO NOTHING;
