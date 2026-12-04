DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
BEGIN
    EXECUTE replace(replace($ddl$
-- Takes locks through the end of the caller's checkout transaction.
CREATE FUNCTION __tm2__.claim_booking_stock(requested_booking bigint, requested_owner integer, until_time timestamptz)
RETURNS text
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $claim$
DECLARE
    booking_record __tm2__.bookings%ROWTYPE;
BEGIN
    SELECT * INTO booking_record
    FROM __tm2__.bookings WHERE id = requested_booking AND owner_user_id = requested_owner FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'missing';
    END IF;
    IF booking_record.state <> 'draft' OR until_time IS NULL OR NOT isfinite(until_time) OR until_time <= statement_timestamp() THEN
        RETURN 'unavailable';
    END IF;
    IF booking_record.event_id IS NOT NULL THEN
        PERFORM 1 FROM __tm2__.events
        WHERE id = booking_record.event_id AND state = 'published'
          AND booking_opens_at <= statement_timestamp() AND booking_closes_at > statement_timestamp()
        FOR SHARE;
        IF NOT FOUND OR booking_record.questionnaire_revision_id IS NULL THEN
            RETURN 'unavailable';
        END IF;
    END IF;

    PERFORM product.id FROM __tm2__.products AS product
    WHERE EXISTS (
        SELECT 1 FROM __tm2__.booking_lines AS line
        WHERE line.booking_id = requested_booking AND line.product_id = product.id
    )
    ORDER BY product.id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'empty';
    END IF;

    IF EXISTS (
        SELECT 1 FROM __tm2__.booking_lines AS line
        JOIN __tm2__.products AS product ON product.id = line.product_id
        JOIN __tm2__.variants AS variant ON variant.id = line.variant_id
        WHERE line.booking_id = requested_booking
          AND (product.state <> 'published' OR variant.retired_at IS NOT NULL
            OR (product.visibility = 'restricted' AND NOT EXISTS (
                SELECT 1 FROM __tm2__.product_groups AS visible
                JOIN __shared__.st_user_group AS membership ON membership.group_id = visible.group_id
                WHERE visible.product_id = product.id AND membership.user_id = requested_owner))
            OR line.stock_pool_id IS NULL OR line.stock_pool_id IS DISTINCT FROM variant.stock_pool_id
            OR line.charge_unit <> variant.charge_unit OR line.currency <> variant.currency
            OR line.unit_price_minor <> variant.price_minor
            OR line.start_date < booking_record.start_date OR line.end_date > booking_record.end_date)
    ) THEN
        RETURN 'quote_changed';
    END IF;
    IF booking_record.event_id IS NULL AND EXISTS (
        SELECT 1 FROM __tm2__.booking_lines AS line
        JOIN __tm2__.event_reserved_dates AS reserved ON reserved.product_id = line.product_id
          AND reserved.use_date >= line.start_date AND reserved.use_date < line.end_date
        WHERE line.booking_id = requested_booking
    ) THEN
        RETURN 'reserved';
    END IF;
    IF booking_record.event_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM __tm2__.booking_lines AS line
        WHERE line.booking_id = requested_booking AND (
            line.participant_id IS NULL
            OR NOT EXISTS (
                SELECT 1 FROM __tm2__.event_variants AS offer WHERE offer.event_id = booking_record.event_id
                  AND offer.product_id = line.product_id AND offer.variant_id = line.variant_id
            )
            OR (SELECT count(*) FROM __tm2__.event_reserved_dates AS reserved
                WHERE reserved.event_id = booking_record.event_id AND reserved.product_id = line.product_id
                  AND reserved.use_date >= line.start_date AND reserved.use_date < line.end_date)
               <> line.end_date - line.start_date
        )
    ) THEN
        RETURN 'reserved';
    END IF;
    IF booking_record.event_id IS NOT NULL AND (
        NOT EXISTS (SELECT 1 FROM __tm2__.participants WHERE booking_id = requested_booking)
        OR EXISTS (
            SELECT 1 FROM __tm2__.participants AS person
            JOIN __tm2__.event_products AS assignment ON assignment.event_id = booking_record.event_id
             AND assignment.required_per_participant
            WHERE person.booking_id = requested_booking AND person.cancelled_at IS NULL
              AND NOT EXISTS (
                  SELECT 1 FROM __tm2__.booking_lines AS line WHERE line.booking_id = requested_booking
                    AND line.participant_id = person.id AND line.product_id = assignment.product_id
              )
        )
        OR EXISTS (
            SELECT 1 FROM __tm2__.participants AS person
            CROSS JOIN LATERAL jsonb_array_elements(
                (SELECT questions FROM __tm2__.questionnaire_revisions WHERE id = booking_record.questionnaire_revision_id)
            ) AS question
            LEFT JOIN __tm2__.participant_answers AS answer ON answer.participant_id = person.id
            WHERE person.booking_id = requested_booking AND person.cancelled_at IS NULL
              AND (question->>'required')::boolean AND NOT COALESCE(answer.answers ? (question->>'key'), false)
        )
    ) THEN
        RETURN 'incomplete';
    END IF;

    IF EXISTS (
        WITH wanted AS (
            SELECT line.stock_pool_id, CASE WHEN line.charge_unit = 'once' THEN NULL ELSE line.start_date + day_offset END AS use_date,
                   sum(line.quantity) AS quantity
            FROM __tm2__.booking_lines AS line
            CROSS JOIN LATERAL generate_series(0, CASE WHEN line.charge_unit = 'once' THEN 0
                 ELSE line.end_date - line.start_date - 1 END) AS day_offset
            WHERE line.booking_id = requested_booking
            GROUP BY line.stock_pool_id, use_date
        )
        SELECT 1 FROM wanted
        JOIN __tm2__.stock_pools AS pool ON pool.id = wanted.stock_pool_id
        WHERE wanted.quantity + COALESCE((
            SELECT sum(other.quantity) FROM __tm2__.booking_lines AS other
            JOIN __tm2__.bookings AS existing ON existing.id = other.booking_id
            LEFT JOIN __tm2__.participants AS person ON person.id = other.participant_id
            WHERE other.stock_pool_id = wanted.stock_pool_id AND existing.state IN ('held', 'confirmed')
              AND person.cancelled_at IS NULL
              AND (wanted.use_date IS NULL OR (other.start_date <= wanted.use_date AND other.end_date > wanted.use_date))
        ), 0) > pool.quantity
    ) THEN
        RETURN 'capacity';
    END IF;

    UPDATE __tm2__.bookings SET state = 'held', hold_expires_at = until_time, version = version + 1
    WHERE id = requested_booking;
    RETURN 'held';
END
$claim$;

REVOKE EXECUTE ON FUNCTION __tm2__.claim_booking_stock(bigint,integer,timestamptz) FROM PUBLIC;

ALTER FUNCTION __tm2__.reserve_event_product(bigint,bigint,bigint[],boolean) RENAME TO reserve_event_product_dates;

-- A timed-out local checkout can still have a paid provider session. Preserve
-- its exclusive claim until the provider reports a terminal expiry.
CREATE FUNCTION __tm2__.reserve_event_product(
    requested_event bigint, requested_product bigint, requested_variants bigint[], is_required boolean
)
RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $reserve$
DECLARE
    reserved_count integer;
BEGIN
    reserved_count := __tm2__.reserve_event_product_dates(requested_event, requested_product, requested_variants, is_required);
    IF reserved_count > 0 AND EXISTS (
        SELECT 1 FROM __tm2__.bookings AS booking
        JOIN __tm2__.booking_lines AS line ON line.booking_id = booking.id
        JOIN __tm2__.event_reserved_dates AS dates ON dates.product_id = line.product_id
          AND dates.use_date >= line.start_date AND dates.use_date < line.end_date
        WHERE booking.event_id IS NULL AND booking.state = 'held'
          AND dates.event_id = requested_event AND dates.product_id = requested_product
    ) THEN
        RAISE EXCEPTION 'Direct booking holds dates for this product'
            USING ERRCODE = '23P01', CONSTRAINT = 'tm2_event_product_direct_booking_conflict';
    END IF;
    RETURN reserved_count;
END
$reserve$;

REVOKE EXECUTE ON FUNCTION __tm2__.reserve_event_product(bigint,bigint,bigint[],boolean) FROM PUBLIC;


CREATE FUNCTION __tm2__.direct_booking_offers(account_id integer, used_on date)
RETURNS TABLE (
    id bigint, product_id bigint, product_name text, variant_name text,
    description text, charge_unit text, price_minor bigint, currency text, stock_pool_id bigint
)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $offers$
    SELECT variant.id, product.id, product.name, variant.name, variant.description,
           variant.charge_unit, variant.price_minor, variant.currency, variant.stock_pool_id
    FROM __shared__.st_users AS account
    JOIN __shared__.et_member_status AS member_status ON member_status.id = account.member_status_id
    CROSS JOIN __tm2__.products AS product
    JOIN __tm2__.variants AS variant ON variant.product_id = product.id
    WHERE account.id = account_id AND used_on IS NOT NULL
      AND product.state = 'published' AND variant.retired_at IS NULL
      AND variant.charge_unit IN ('night', 'day', 'once')
      AND (product.visibility = 'authenticated' OR EXISTS (
          SELECT 1 FROM __tm2__.product_groups AS visible
          JOIN __shared__.st_user_group AS membership ON membership.group_id = visible.group_id
          WHERE visible.product_id = product.id AND membership.user_id = account.id
      ))
      AND (NOT EXISTS (SELECT 1 FROM __tm2__.variant_rates AS rule WHERE rule.product_id = product.id)
           OR EXISTS (
               SELECT 1 FROM __tm2__.variant_rates AS rate
               JOIN __shared__.et_user_age_groups AS age_group ON age_group.id = rate.age_group_id
               WHERE rate.variant_id = variant.id AND account.user_birth_date <= used_on
                 AND age_group.age @> extract(year FROM age(used_on, account.user_birth_date))::integer
                 AND rate.is_member = (
                      lower(member_status.status) = 'member' AND (
                        COALESCE(account.membership_validity @> used_on, false) OR EXISTS (
                            SELECT 1 FROM __tm2__.membership_terms AS term
                            WHERE term.user_id = account.id AND term.revoked_at IS NULL AND term.valid_dates @> used_on
                        )
                      )
                 )
           ));
$offers$;

CREATE FUNCTION __tm2__.create_direct_booking_draft(
    account_id integer, variant_id bigint, use_start date, use_end date,
    units integer, expected_price bigint, expected_currency text
)
RETURNS TABLE (booking_id bigint, amount_minor bigint, currency text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $draft$
DECLARE
    offer record;
    draft_id bigint;
    charged_units integer;
BEGIN
    IF NOT isfinite(use_start) OR NOT isfinite(use_end) OR use_end <= use_start OR units <= 0
        OR use_start < (statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date THEN
        RETURN;
    END IF;
    SELECT * INTO offer FROM __tm2__.direct_booking_offers(account_id, use_start) AS choice
    WHERE choice.id = variant_id AND choice.price_minor = expected_price AND choice.currency = expected_currency;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    IF offer.charge_unit = 'once' AND use_end <> use_start + 1 THEN
        RETURN;
    END IF;
    IF EXISTS (
        SELECT 1 FROM __tm2__.event_reserved_dates AS reserved
        WHERE reserved.product_id = offer.product_id AND reserved.use_date >= use_start AND reserved.use_date < use_end
    ) THEN
        RAISE EXCEPTION 'Product is reserved for an event'
            USING ERRCODE = '23P01', CONSTRAINT = 'tm2_direct_booking_event_conflict';
    END IF;

    charged_units := CASE WHEN offer.charge_unit = 'once' THEN 1 ELSE use_end - use_start END;
    INSERT INTO __tm2__.bookings (owner_user_id, start_date, end_date)
    VALUES (account_id, use_start, use_end)
    RETURNING id INTO draft_id;
    INSERT INTO __tm2__.booking_lines (booking_id, product_id, variant_id, stock_pool_id, start_date, end_date,
        quantity, charge_unit, charged_units, unit_price_minor, currency)
    VALUES (draft_id, offer.product_id, offer.id, offer.stock_pool_id, use_start, use_end,
        units, offer.charge_unit, charged_units, offer.price_minor, offer.currency);
    RETURN QUERY SELECT draft_id, offer.price_minor * units * charged_units, offer.currency;
END
$draft$;

REVOKE EXECUTE ON FUNCTION __tm2__.direct_booking_offers(integer,date) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.create_direct_booking_draft(integer,bigint,date,date,integer,bigint,text) FROM PUBLIC;


CREATE FUNCTION __tm2__.list_my_bookings(account_id integer, page_after bigint, page_offset integer, page_limit integer)
RETURNS TABLE (
    id bigint, event_id bigint, title text, start_date date, end_date date, state text,
    amount_minor bigint, currency text
)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $bookings$
    SELECT booking.id, booking.event_id, COALESCE(event.name, lines.title, 'Booking'),
           booking.start_date, booking.end_date, booking.state, COALESCE(lines.amount, 0), COALESCE(lines.currency, 'NZD')
    FROM (
        SELECT id, event_id, start_date, end_date, state
        FROM __tm2__.bookings WHERE owner_user_id = account_id AND id > page_after
        ORDER BY id OFFSET page_offset LIMIT page_limit
    ) AS booking
    LEFT JOIN __tm2__.events AS event ON event.id = booking.event_id
    LEFT JOIN LATERAL (
        SELECT min(product.name) AS title, sum(line.unit_price_minor::numeric * line.quantity * line.charged_units)::bigint AS amount,
               min(line.currency) AS currency
        FROM __tm2__.booking_lines AS line
        JOIN __tm2__.products AS product ON product.id = line.product_id WHERE line.booking_id = booking.id
    ) AS lines ON true
    ORDER BY booking.id;
$bookings$;

REVOKE EXECUTE ON FUNCTION __tm2__.list_my_bookings(integer,bigint,integer,integer) FROM PUBLIC;

$ddl$, '__tm2__', ns), '__shared__', quote_ident(current_schema()));
END
$migration$;

INSERT INTO et_resource (name)
SELECT 'tm2Bookings'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name) = 'tm2bookings');

INSERT INTO st_group_resource (group_id, resource_id, access_level_id, access_scope_id)
SELECT groups.id, resource.id, method.id, scope.id
FROM st_group AS groups
CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method
CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('user', 'admin', 'sysadmin')
  AND lower(resource.name) = 'tm2bookings'
  AND lower(method.name) IN ('get', 'post')
  AND lower(scope.name) = 'own'
ON CONFLICT DO NOTHING;
