-- A historical event has calendar dates. It cannot publish, take reservations,
-- expire holds or start checkout. Keep source IDs distinct from live TM2 IDs.
CREATE VIEW vt_tm2_history_events WITH (security_invoker=true) AS
SELECT 'legacy:trip:' || t.id AS event_key, t.id AS source_id,
       t.owner_id AS owner_user_id, t.trip_name AS name, t.location, t.description,
       t.from_date AS start_date, t.to_date AS end_date, t.max_participants,
       t.questionnaire_revision_id AS source_revision_id,
       t.trip_cost_group_id AS cost_group_id, t.trip_type_id, t.difficulty_level_id,
       t.trip_status_id, s.status AS source_status, t.version, t.created, t.modified,
       CASE WHEN t.from_date IS NULL OR t.to_date IS NULL OR t.to_date<t.from_date THEN 'needs_review'
            WHEN t.to_date < (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date THEN 'ended'
            ELSE 'original_schedule' END AS state
FROM at_trips t LEFT JOIN et_trip_status s ON s.id=t.trip_status_id;

-- Read current ownership, recorded prices and payment status from the source.
-- A receipt, a current rate and a percentage paid are not booking prices.
CREATE VIEW vt_tm2_history_bookings WITH (security_invoker=true) AS
SELECT 'legacy:booking:' || b.id AS booking_key, b.id AS source_id, b.owner_id AS owner_user_id,
       e.event_key, b.trip_id AS source_trip_id, e.name AS title,
       b.from_date AS starts_at, b.to_date AS ends_at,
       b.from_date::date AS start_date, b.to_date::date AS end_date,
       b.questionnaire_revision_id AS source_revision_id,
       b.booking_status_id AS source_status_id,
       CASE WHEN b.free_confirmed_at IS NOT NULL AND b.booking_status_id=3 THEN 'Confirmed'
            ELSE COALESCE(s.status,'Unknown') END AS source_status,
       CASE WHEN s.id IS NULL THEN 'needs_review'
            WHEN b.free_confirmed_at IS NOT NULL AND b.booking_status_id=3 THEN 'confirmed'
            WHEN b.booking_status_id=2 THEN 'cancelled'
            WHEN b.booking_status_id=3 THEN 'paid'
            WHEN b.booking_status_id=4 THEN 'partially_paid'
            ELSE 'original' END AS state,
       b.booking_price AS recorded_amount, NULLIF(btrim(b.currency),'') AS currency,
       CASE WHEN upper(btrim(b.currency))='NZD' AND b.booking_price*100=trunc(b.booking_price*100)
                 AND b.booking_price BETWEEN 0 AND 92233720368547758.07
            THEN (b.booking_price*100)::bigint END AS amount_minor,
       EXISTS(SELECT FROM at_payments p WHERE p.booking_id=b.id) AS has_payment_history,
       array_remove(ARRAY[
           CASE WHEN e.event_key IS NULL THEN 'missing_trip' END,
           CASE WHEN u.id IS NULL THEN 'missing_owner' END,
           CASE WHEN s.id IS NULL THEN 'missing_status' END,
           CASE WHEN b.from_date IS NULL OR b.to_date IS NULL THEN 'missing_dates'
                WHEN b.to_date<=b.from_date THEN 'nonpositive_interval' END,
           CASE WHEN b.from_date::date<e.start_date OR b.to_date::date>e.end_date THEN 'outside_trip' END,
           CASE WHEN b.booking_price IS NULL THEN 'no_recorded_price' END,
           CASE WHEN NULLIF(btrim(b.currency),'') IS NULL THEN 'no_currency' END
       ],NULL) AS review_reasons
FROM at_bookings b
LEFT JOIN vt_tm2_history_events e ON e.source_id=b.trip_id
LEFT JOIN st_users u ON u.id=b.owner_id
LEFT JOIN et_booking_status s ON s.id=b.booking_status_id;

-- Durable cutover register. This is a reconciliation snapshot, never an
-- authorization source. Do not duplicate answers, contact data or provider IDs.
CREATE TABLE at_tm2_history_import (
    record_key text PRIMARY KEY,
    kind text NOT NULL CHECK(kind IN ('trip','booking','participant','payment','refund','revision')),
    source_id bigint NOT NULL,
    parent_key text,
    source_revision_id bigint,
    start_date date,
    end_date date,
    state text NOT NULL,
    recorded_amount numeric,
    amount_minor bigint,
    currency text,
    review_reasons text[] NOT NULL DEFAULT '{}',
    imported_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(kind,source_id),
    CHECK(record_key='legacy:'||kind||':'||source_id),
    CHECK(amount_minor IS NULL OR (currency IS NOT NULL AND upper(currency)='NZD'))
);
CREATE INDEX at_tm2_history_import_parent_idx ON at_tm2_history_import(parent_key);
REVOKE ALL ON at_tm2_history_import FROM PUBLIC;
REVOKE ALL ON vt_tm2_history_events,vt_tm2_history_bookings FROM PUBLIC;

-- Use one consistent source set throughout conversion. No legacy rows are written.
LOCK TABLE at_trips,at_bookings,at_booking_people,at_payments,at_refunds,
    at_questionnaire_revisions IN SHARE MODE;
INSERT INTO at_tm2_history_import(record_key,kind,source_id,state)
SELECT 'legacy:revision:'||id,'revision',id,'published' FROM at_questionnaire_revisions;
INSERT INTO at_tm2_history_import(record_key,kind,source_id,source_revision_id,start_date,end_date,state,review_reasons)
SELECT event_key,'trip',source_id,source_revision_id,start_date,end_date,state,
       CASE WHEN state='needs_review' THEN ARRAY['invalid_dates'] ELSE '{}'::text[] END
FROM vt_tm2_history_events;
INSERT INTO at_tm2_history_import(record_key,kind,source_id,parent_key,source_revision_id,start_date,end_date,
                                   state,recorded_amount,amount_minor,currency,review_reasons)
SELECT booking_key,'booking',source_id,'legacy:trip:'||source_trip_id,source_revision_id,start_date,end_date,
       state,recorded_amount,amount_minor,currency,review_reasons FROM vt_tm2_history_bookings;
INSERT INTO at_tm2_history_import(record_key,kind,source_id,parent_key,source_revision_id,state)
SELECT 'legacy:participant:'||id,'participant',id,'legacy:booking:'||booking_id,questionnaire_revision_id,'recorded'
FROM at_booking_people;
INSERT INTO at_tm2_history_import(record_key,kind,source_id,parent_key,state,recorded_amount,currency)
SELECT 'legacy:payment:'||p.id,'payment',p.id,'legacy:booking:'||p.booking_id,'recorded',p.amount,b.currency
FROM at_payments p LEFT JOIN vt_tm2_history_bookings b ON b.source_id=p.booking_id
UNION ALL
SELECT 'legacy:refund:'||r.id,'refund',r.id,'legacy:payment:'||r.payment_id,'recorded',r.amount,b.currency
FROM at_refunds r LEFT JOIN at_payments p ON p.id=r.payment_id
LEFT JOIN vt_tm2_history_bookings b ON b.source_id=p.booking_id;
UPDATE at_tm2_history_import SET amount_minor=CASE
    WHEN upper(currency)='NZD' AND recorded_amount*100=trunc(recorded_amount*100)
        AND recorded_amount BETWEEN 0 AND 92233720368547758.07 THEN (recorded_amount*100)::bigint END,
    review_reasons=CASE WHEN currency IS NULL THEN ARRAY['no_currency'] ELSE '{}'::text[] END
WHERE kind IN ('payment','refund');

UPDATE at_tm2_history_import i SET review_reasons=array_append(review_reasons,'missing_parent')
WHERE kind IN ('booking','participant','payment','refund')
  AND NOT EXISTS (SELECT FROM at_tm2_history_import p WHERE p.record_key=i.parent_key);
UPDATE at_tm2_history_import i SET review_reasons=array_append(review_reasons,'missing_revision')
WHERE source_revision_id IS NOT NULL AND NOT EXISTS (
    SELECT FROM at_tm2_history_import r WHERE r.kind='revision' AND r.source_id=i.source_revision_id);

DO $reconcile$
BEGIN
    IF EXISTS (
        SELECT FROM (VALUES
            ('trip',(SELECT count(*) FROM at_trips)),
            ('booking',(SELECT count(*) FROM at_bookings)),
            ('participant',(SELECT count(*) FROM at_booking_people)),
            ('payment',(SELECT count(*) FROM at_payments)),
            ('refund',(SELECT count(*) FROM at_refunds)),
            ('revision',(SELECT count(*) FROM at_questionnaire_revisions))
        ) totals(kind,expected)
        WHERE totals.expected<>(SELECT count(*) FROM at_tm2_history_import i WHERE i.kind=totals.kind)
    ) THEN RAISE EXCEPTION 'Historical record count mismatch'; END IF;
    IF EXISTS (
        SELECT 'payment',id,amount FROM at_payments
        UNION ALL SELECT 'refund',id,amount FROM at_refunds
        UNION ALL SELECT 'booking',id,booking_price FROM at_bookings
        EXCEPT ALL SELECT kind,source_id,recorded_amount FROM at_tm2_history_import
    ) THEN RAISE EXCEPTION 'Historical ledger conversion mismatch'; END IF;
    IF EXISTS (
        SELECT FROM at_tm2_history_import i JOIN at_bookings b ON i.kind='booking' AND i.source_id=b.id
        WHERE i.amount_minor IS NOT NULL AND (i.amount_minor::numeric/100) IS DISTINCT FROM b.booking_price
    ) THEN RAISE EXCEPTION 'Historical amount mismatch'; END IF;
END
$reconcile$;
