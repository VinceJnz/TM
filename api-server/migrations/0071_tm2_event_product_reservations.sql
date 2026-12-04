DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
BEGIN
    EXECUTE replace($ddl$
-- Reserve the product across variants. Bookings must take the same product lock
-- before claiming stock, including when the booking is made directly.
CREATE FUNCTION __tm2__.reserve_event_product(
    requested_event bigint, requested_product bigint, requested_variants bigint[], is_required boolean
)
RETURNS integer
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $reserve$
DECLARE
    event_record __tm2__.events%ROWTYPE;
    first_date date;
    last_date date;
    ends_local timestamp;
    variant_count integer;
    reserves_days boolean;
    reserved_dates integer;
BEGIN
    SELECT * INTO event_record FROM __tm2__.events
    WHERE id = requested_event AND state IN ('draft', 'published') FOR UPDATE;
    IF NOT FOUND OR NOT isfinite(event_record.starts_at) OR NOT isfinite(event_record.ends_at) THEN
        RETURN 0;
    END IF;
    PERFORM 1 FROM __tm2__.products WHERE id = requested_product AND state = 'published' FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 0;
    END IF;

    SELECT count(*), bool_or(charge_unit = 'day') INTO variant_count, reserves_days
    FROM __tm2__.variants
    WHERE product_id = requested_product AND id = ANY(requested_variants)
      AND retired_at IS NULL AND charge_unit IN ('night', 'day');
    IF variant_count = 0 OR variant_count <> cardinality(requested_variants) THEN
        RETURN 0;
    END IF;

    first_date := (event_record.starts_at AT TIME ZONE event_record.time_zone)::date;
    ends_local := event_record.ends_at AT TIME ZONE event_record.time_zone;
    last_date := ends_local::date;
    IF reserves_days AND ends_local::time > TIME '00:00' THEN
        last_date := last_date + 1;
    END IF;
    IF last_date <= first_date THEN
        RETURN 0;
    END IF;
    IF EXISTS (
        SELECT 1 FROM __tm2__.booking_lines AS line
        JOIN __tm2__.bookings AS booking ON booking.id = line.booking_id
        WHERE line.product_id = requested_product AND booking.event_id IS NULL
          AND (booking.state = 'confirmed' OR (booking.state = 'held' AND booking.hold_expires_at > statement_timestamp()))
          AND line.start_date < last_date AND line.end_date > first_date
    ) THEN
        RAISE EXCEPTION 'Direct booking overlaps event product reservation'
            USING ERRCODE = '23P01', CONSTRAINT = 'tm2_event_product_direct_booking_conflict';
    END IF;

    INSERT INTO __tm2__.event_products (event_id, product_id, required_per_participant)
    VALUES (requested_event, requested_product, is_required);
    INSERT INTO __tm2__.event_variants (event_id, product_id, variant_id)
    SELECT requested_event, requested_product, variant FROM unnest(requested_variants) AS variant;
    INSERT INTO __tm2__.event_reserved_dates (product_id, use_date, event_id)
    SELECT requested_product, first_date + day_offset, requested_event
    FROM generate_series(0, last_date - first_date - 1) AS day_offset;
    GET DIAGNOSTICS reserved_dates = ROW_COUNT;
    RETURN reserved_dates;
END
$reserve$;

REVOKE EXECUTE ON FUNCTION __tm2__.reserve_event_product(bigint,bigint,bigint[],boolean) FROM PUBLIC;
$ddl$, '__tm2__', ns);
END
$migration$;
