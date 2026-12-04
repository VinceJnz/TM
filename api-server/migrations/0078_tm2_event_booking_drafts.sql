DO $migration$
DECLARE
    tm2 text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
    shared text := quote_ident(current_schema());
BEGIN
    EXECUTE replace(replace($ddl$
CREATE FUNCTION __tm2__.bookable_events()
RETURNS TABLE (id bigint, name text, description text, starts_at timestamptz, ends_at timestamptz, time_zone text)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $events$
    SELECT id, name, description, starts_at, ends_at, time_zone
    FROM __tm2__.events
    WHERE state = 'published' AND booking_opens_at <= statement_timestamp()
      AND booking_closes_at > statement_timestamp();
$events$;

CREATE FUNCTION __tm2__.event_booking_form(requested_event bigint)
RETURNS TABLE (id bigint, name text, starts_on date, ends_on date, questionnaire_revision_id bigint, questions jsonb)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $form$
    SELECT event.id, event.name, (event.starts_at AT TIME ZONE event.time_zone)::date,
        (SELECT max(use_date)+1 FROM __tm2__.event_reserved_dates WHERE event_id = event.id),
        revision.id, revision.questions
    FROM __tm2__.events AS event
    JOIN __tm2__.questionnaire_revisions AS revision ON revision.id = event.questionnaire_revision_id
    WHERE event.id = requested_event AND event.state = 'published'
      AND event.booking_opens_at <= statement_timestamp() AND event.booking_closes_at > statement_timestamp();
$form$;

CREATE FUNCTION __tm2__.event_participant_eligibility(
    requester integer, requested_member integer, guest_birth_date date, event_date date
)
RETURNS TABLE (name text, age_group_id integer, is_member boolean)
LANGUAGE sql STABLE
SET search_path = pg_catalog
AS $person$
    SELECT candidate.name, age_group.id, candidate.is_member
    FROM (
        SELECT account.name::text, account.user_birth_date AS birth_date,
            lower(membership.status) = 'member'
            AND (COALESCE(account.membership_validity @> event_date, false) OR EXISTS (
                SELECT 1 FROM __tm2__.membership_terms AS term WHERE term.user_id = account.id
                  AND term.revoked_at IS NULL AND term.valid_dates @> event_date
            )) AS is_member
        FROM __shared__.st_users AS account
        JOIN __shared__.et_member_status AS membership ON membership.id = account.member_status_id
        JOIN __shared__.et_user_account_status AS status ON status.id = account.user_account_status_id
        WHERE account.id = requested_member AND guest_birth_date IS NULL AND lower(status.status) = 'active'
          AND (account.id = requester OR NOT COALESCE(account.user_account_hidden, false))
        UNION ALL
        SELECT ''::text, guest_birth_date, false WHERE requested_member IS NULL
    ) AS candidate
    LEFT JOIN __shared__.et_user_age_groups AS age_group ON
        age_group.age @> extract(year FROM age(event_date, candidate.birth_date))::integer
    WHERE candidate.birth_date <= event_date;
$person$;

CREATE FUNCTION __tm2__.event_participant_offers(
    requested_event bigint, requester integer, requested_member integer, guest_birth_date date
)
RETURNS TABLE (
    id bigint, product_id bigint, product_name text, variant_name text, charge_unit text,
    price_minor bigint, currency text, required_per_participant boolean, stock_pool_id bigint
)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $offers$
    SELECT variant.id, product.id, product.name, variant.name, variant.charge_unit, variant.price_minor,
        variant.currency, assignment.required_per_participant, variant.stock_pool_id
    FROM __tm2__.event_booking_form(requested_event) AS form
    CROSS JOIN LATERAL __tm2__.event_participant_eligibility(requester, requested_member, guest_birth_date, form.starts_on) AS person
    JOIN __tm2__.event_products AS assignment ON assignment.event_id = form.id
    JOIN __tm2__.products AS product ON product.id = assignment.product_id
    JOIN __tm2__.event_variants AS allowed ON allowed.event_id = form.id AND allowed.product_id = product.id
    JOIN __tm2__.variants AS variant ON variant.id = allowed.variant_id
    WHERE product.state = 'published' AND variant.retired_at IS NULL AND variant.charge_unit IN ('night', 'day')
      AND (product.visibility = 'authenticated' OR EXISTS (
          SELECT 1 FROM __tm2__.product_groups AS visible
          JOIN __shared__.st_user_group AS membership ON membership.group_id = visible.group_id
          WHERE visible.product_id = product.id AND membership.user_id = requester
      ))
      AND (NOT EXISTS (SELECT 1 FROM __tm2__.variant_rates WHERE product_id = product.id) OR EXISTS (
          SELECT 1 FROM __tm2__.variant_rates AS rate WHERE rate.variant_id = variant.id
            AND rate.age_group_id = person.age_group_id AND rate.is_member = person.is_member
      ));
$offers$;

CREATE FUNCTION __tm2__.search_event_participants(requester integer, search_text text)
RETURNS TABLE (id integer, name text)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $find$
    SELECT account.id, account.name::text FROM __shared__.st_users AS account
    JOIN __shared__.et_user_account_status AS status ON status.id = account.user_account_status_id
    WHERE length(btrim(search_text)) >= 2 AND lower(status.status) = 'active'
      AND (account.id = requester OR NOT COALESCE(account.user_account_hidden, false))
      AND strpos(lower(account.name), lower(btrim(search_text))) > 0
    ORDER BY lower(account.name), account.id LIMIT 25;
$find$;

CREATE FUNCTION __tm2__.create_event_booking_draft(
    requested_event bigint, requester integer, requested_revision bigint, people jsonb
)
RETURNS TABLE (booking_id bigint, amount_minor bigint, currency text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $draft$
DECLARE
    event_record __tm2__.events%ROWTYPE;
    selected_date date;
    first_date date;
    last_date date;
    new_booking bigint;
    new_participant bigint;
    submitted record;
    person record;
    choice record;
    offer record;
BEGIN
    SELECT * INTO event_record FROM __tm2__.events WHERE id = requested_event AND state = 'published'
      AND questionnaire_revision_id = requested_revision
      AND booking_opens_at <= statement_timestamp() AND booking_closes_at > statement_timestamp()
    FOR SHARE;
    IF NOT FOUND OR COALESCE(jsonb_array_length(people), 0) = 0 THEN
        RETURN;
    END IF;
    selected_date := (event_record.starts_at AT TIME ZONE event_record.time_zone)::date;
    SELECT min(entry.start_date), max(entry.end_date) INTO first_date, last_date
    FROM jsonb_to_recordset(people) AS entry(start_date date, end_date date);
    INSERT INTO __tm2__.bookings (owner_user_id, event_id, questionnaire_revision_id, start_date, end_date,
        cancellation_cutoff_at, cancellation_penalty_bps)
    VALUES (requester, requested_event, requested_revision, first_date, last_date,
        event_record.cancellation_cutoff_at, event_record.cancellation_penalty_bps)
    RETURNING id INTO new_booking;

    FOR submitted IN SELECT * FROM jsonb_to_recordset(people) AS entry(
        account_id integer, display_name text, birth_date date, start_date date, end_date date, choices jsonb, answers jsonb
    ) LOOP
        SELECT * INTO person FROM __tm2__.event_participant_eligibility(
            requester, submitted.account_id, submitted.birth_date, selected_date);
        IF NOT FOUND OR submitted.start_date < selected_date OR submitted.end_date <= submitted.start_date THEN
            RAISE EXCEPTION 'Invalid event participant' USING ERRCODE = '23514', CONSTRAINT = 'tm2_event_participant';
        END IF;
        INSERT INTO __tm2__.participants (booking_id, user_id, display_name, guest_birth_date, eligibility_date,
            age_group_id, member_rate_eligible)
        VALUES (new_booking, submitted.account_id,
            CASE WHEN submitted.account_id IS NULL THEN submitted.display_name ELSE person.name END,
            submitted.birth_date, selected_date, person.age_group_id, person.is_member)
        RETURNING id INTO new_participant;
        INSERT INTO __tm2__.participant_answers (participant_id, booking_id, questionnaire_revision_id, answers)
        VALUES (new_participant, new_booking, requested_revision, submitted.answers);

        FOR choice IN SELECT * FROM jsonb_to_recordset(submitted.choices) AS entry(variant_id bigint, price_minor bigint)
        LOOP
            SELECT * INTO offer FROM __tm2__.event_participant_offers(
                requested_event, requester, submitted.account_id, submitted.birth_date
            ) AS available WHERE available.id = choice.variant_id AND available.price_minor = choice.price_minor
                AND available.currency = 'NZD';
            IF NOT FOUND OR (
                SELECT count(*) FROM __tm2__.event_reserved_dates AS reserved
                WHERE reserved.product_id = offer.product_id AND reserved.event_id = requested_event
                  AND reserved.use_date >= submitted.start_date AND reserved.use_date < submitted.end_date
            ) <> submitted.end_date - submitted.start_date THEN
                RAISE EXCEPTION 'Event product unavailable' USING ERRCODE = '23514', CONSTRAINT = 'tm2_event_variant';
            END IF;
            INSERT INTO __tm2__.booking_lines (booking_id, participant_id, product_id, variant_id, stock_pool_id,
                start_date, end_date, quantity, charge_unit, charged_units, unit_price_minor, currency)
            VALUES (new_booking, new_participant, offer.product_id, offer.id, offer.stock_pool_id,
                submitted.start_date, submitted.end_date, 1, offer.charge_unit,
                submitted.end_date - submitted.start_date, offer.price_minor, offer.currency);
        END LOOP;
        IF EXISTS (
            SELECT 1 FROM __tm2__.event_products AS assignment
            WHERE assignment.event_id = requested_event AND assignment.required_per_participant AND NOT EXISTS (
                SELECT 1 FROM __tm2__.booking_lines AS line
                WHERE line.participant_id = new_participant AND line.product_id = assignment.product_id
            )
        ) THEN
            RAISE EXCEPTION 'Missing required event product'
                USING ERRCODE = '23514', CONSTRAINT = 'tm2_event_variant_required';
        END IF;
    END LOOP;
    RETURN QUERY SELECT new_booking, COALESCE(sum(line.unit_price_minor::numeric * line.charged_units), 0)::bigint, 'NZD'::text
    FROM __tm2__.booking_lines AS line WHERE line.booking_id = new_booking;
END
$draft$;

ALTER FUNCTION __tm2__.prepare_booking_checkout(bigint,integer,bigint,text,timestamptz)
    RENAME TO prepare_booking_checkout_stock;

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
AS $checkout$
DECLARE
    booking_record __tm2__.bookings%ROWTYPE;
BEGIN
    SELECT * INTO booking_record FROM __tm2__.bookings
    WHERE id = requested_booking AND owner_user_id = requested_owner FOR UPDATE;
    IF booking_record.state = 'draft' AND booking_record.event_id IS NOT NULL
       AND EXISTS (SELECT 1 FROM __tm2__.event_booking_form(booking_record.event_id))
       AND EXISTS (
           SELECT 1 FROM __tm2__.participants AS participant
           JOIN __tm2__.booking_lines AS line ON line.participant_id = participant.id
           WHERE participant.booking_id = requested_booking
             AND NOT EXISTS (
                 SELECT 1 FROM __tm2__.event_participant_offers(
                     booking_record.event_id, requested_owner, participant.user_id, participant.guest_birth_date
                 ) AS offer WHERE offer.id = line.variant_id AND offer.price_minor = line.unit_price_minor
                     AND offer.currency = line.currency
             )
       ) THEN
        result := 'quote_changed';
        RETURN NEXT;
        RETURN;
    END IF;
    RETURN QUERY SELECT * FROM __tm2__.prepare_booking_checkout_stock(
        requested_booking, requested_owner, expected_total, expected_currency, requested_at);
END
$checkout$;

REVOKE EXECUTE ON FUNCTION __tm2__.bookable_events() FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.event_booking_form(bigint) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.event_participant_eligibility(integer,integer,date,date) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.event_participant_offers(bigint,integer,integer,date) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.search_event_participants(integer,text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.create_event_booking_draft(bigint,integer,bigint,jsonb) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.prepare_booking_checkout(bigint,integer,bigint,text,timestamptz) FROM PUBLIC;
$ddl$, '__tm2__', tm2), '__shared__', shared);
END
$migration$;
