-- Existing named leaders, response committees, dates and booking ledgers are unchanged.
ALTER TABLE at_tm2_events
    ALTER COLUMN leader_user_id DROP NOT NULL,
    ADD COLUMN location text NOT NULL DEFAULT '',
    ADD COLUMN trip_type_id integer REFERENCES et_trip_type(id),
    ADD COLUMN planning_group_id integer REFERENCES st_group(id),
    ADD COLUMN advertised boolean NOT NULL DEFAULT false,
    ADD COLUMN capacity integer CHECK (capacity > 0),
    ADD COLUMN creation_name text,
    ADD COLUMN creation_start timestamptz,
    ADD CONSTRAINT event_contact CHECK (leader_user_id IS NOT NULL OR planning_group_id IS NOT NULL),
    ADD CONSTRAINT published_leader CHECK (state <> 'published' OR leader_user_id IS NOT NULL);
-- Retain the original import identity even when a generated draft is later edited.
CREATE UNIQUE INDEX event_creation_identity ON at_tm2_events(creation_name,creation_start)
    WHERE creation_name IS NOT NULL;
CREATE INDEX event_booking_lookup ON at_tm2_bookings(event_id) WHERE event_id IS NOT NULL;

CREATE TABLE at_tm2_trip_volunteers (
    event_id bigint NOT NULL REFERENCES at_tm2_events(id),
    user_id integer NOT NULL REFERENCES st_users(id),
    volunteered_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY(event_id,user_id)
);

DO $migration$
DECLARE
    app text := quote_ident(current_schema());
    routine oid;
    body text;
    updated text;
BEGIN
    EXECUTE replace($ddl$
CREATE FUNCTION __app__.volunteer_for_trip(target bigint, actor integer, interested boolean)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
BEGIN
    PERFORM 1 FROM __app__.at_tm2_events e WHERE e.id=target AND e.advertised AND e.state='draft'
        AND e.starts_at>statement_timestamp() AND e.leader_user_id IS NULL FOR UPDATE;
    IF NOT FOUND THEN RETURN false; END IF;
    IF interested THEN
        IF NOT __app__.is_member_on(actor,(statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date)
           AND NOT __app__.is_member_on(actor,(SELECT (starts_at AT TIME ZONE time_zone)::date
               FROM __app__.at_tm2_events WHERE id=target)) THEN RETURN false; END IF;
        INSERT INTO __app__.at_tm2_trip_volunteers(event_id,user_id) VALUES(target,actor) ON CONFLICT DO NOTHING;
    ELSE
        DELETE FROM __app__.at_tm2_trip_volunteers WHERE event_id=target AND user_id=actor;
    END IF;
    RETURN true;
END
$fn$;
REVOKE ALL ON FUNCTION __app__.volunteer_for_trip(bigint,integer,boolean) FROM PUBLIC;

CREATE FUNCTION __app__.reserve_planned_product(target bigint, product bigint, variants bigint[], required boolean, expected bigint)
RETURNS integer LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE days integer;
BEGIN
    PERFORM 1 FROM __app__.at_tm2_events WHERE id=target AND state='draft'
        AND (expected IS NULL OR version=expected) FOR UPDATE;
    IF NOT FOUND THEN RETURN -1; END IF;
    days := __app__.reserve_event_product(target,product,variants,required);
    IF days>0 THEN UPDATE __app__.at_tm2_events SET version=version+1 WHERE id=target; END IF;
    RETURN days;
END
$fn$;
REVOKE ALL ON FUNCTION __app__.reserve_planned_product(bigint,bigint,bigint[],boolean,bigint) FROM PUBLIC;

CREATE FUNCTION __app__.event_has_bookings(target bigint) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fn$
    SELECT EXISTS(SELECT FROM __app__.at_tm2_bookings WHERE event_id=target)
$fn$;
REVOKE ALL ON FUNCTION __app__.event_has_bookings(bigint) FROM PUBLIC;

-- Serialize draft creation, edits and conflict checks. Event bookings take a
-- shared lock on the same event before copying dates and cancellation terms.
CREATE FUNCTION __app__.plan_event(operation text, target bigint, expected bigint, input jsonb)
RETURNS TABLE(result text, trip_id bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE
    previous __app__.at_tm2_events%ROWTYPE;
    proposed __app__.at_tm2_events%ROWTYPE;
    assignment record;
    moving boolean := false;
BEGIN
    IF operation IS NULL OR operation NOT IN ('preview','create','edit','cancel','advertise','unlist') THEN
        RAISE EXCEPTION 'Unknown planning action';
    END IF;
    IF operation <> 'preview' THEN PERFORM pg_advisory_xact_lock(7462026,91); END IF;
    IF operation IN ('edit','cancel','advertise','unlist') THEN
        SELECT e.* INTO previous FROM __app__.at_tm2_events e WHERE e.id=target FOR UPDATE;
        IF NOT FOUND THEN RETURN QUERY SELECT 'missing',target; RETURN; END IF;
        IF previous.version IS DISTINCT FROM expected THEN RETURN QUERY SELECT 'stale',target; RETURN; END IF;
        IF previous.state='cancelled' OR (previous.state='published' AND previous.ends_at<=statement_timestamp()) THEN
            RETURN QUERY SELECT 'closed',target; RETURN;
        END IF;
        IF operation IN ('advertise','unlist') THEN
            IF previous.state<>'draft' OR (operation='advertise' AND previous.starts_at<=statement_timestamp()) THEN
                RETURN QUERY SELECT 'closed',target; RETURN;
            END IF;
            IF operation='advertise' AND (previous.trip_type_id IS NULL OR btrim(previous.location)='') THEN
                RETURN QUERY SELECT 'details',target; RETURN;
            END IF;
            UPDATE __app__.at_tm2_events SET advertised=(operation='advertise'),version=version+1 WHERE id=target;
            RETURN QUERY SELECT 'updated',target; RETURN;
        END IF;
        IF operation='cancel' THEN
            IF __app__.event_has_bookings(target) THEN RETURN QUERY SELECT 'booked',target; RETURN; END IF;
            PERFORM p.id FROM __app__.at_tm2_products p JOIN __app__.at_tm2_event_products a ON p.id=a.product_id
                WHERE a.event_id=target ORDER BY p.id FOR UPDATE OF p;
            DELETE FROM __app__.at_tm2_event_reserved_dates WHERE event_id=target;
            UPDATE __app__.at_tm2_events SET state='cancelled',advertised=false,version=version+1 WHERE id=target;
            RETURN QUERY SELECT 'cancelled',target; RETURN;
        END IF;
    END IF;
    proposed := jsonb_populate_record(NULL::__app__.at_tm2_events,input);
    IF (previous.advertised OR previous.state='published') AND
       (proposed.trip_type_id IS NULL OR btrim(proposed.location)='') THEN RETURN QUERY SELECT 'details',target; RETURN; END IF;
    IF (proposed.trip_type_id IS NOT NULL AND NOT EXISTS (SELECT FROM __app__.et_trip_type WHERE id=proposed.trip_type_id))
       OR NOT EXISTS (SELECT FROM pg_timezone_names WHERE name=proposed.time_zone)
       OR NOT EXISTS (SELECT FROM __app__.st_group WHERE id=proposed.committee_group_id)
       OR (proposed.planning_group_id IS NOT NULL AND NOT EXISTS (
            SELECT FROM __app__.st_group WHERE id=proposed.planning_group_id))
       OR (proposed.leader_user_id IS NULL AND (proposed.planning_group_id IS NULL OR previous.state='published')) THEN
        RETURN QUERY SELECT 'assignment',target; RETURN;
    END IF;
    IF proposed.leader_user_id IS NOT NULL AND NOT EXISTS (
        SELECT FROM __app__.st_users u JOIN __app__.et_user_account_status s ON s.id=u.user_account_status_id
        WHERE u.id=proposed.leader_user_id AND lower(s.status)='active'
          AND __app__.is_member_on(u.id,(proposed.starts_at AT TIME ZONE proposed.time_zone)::date)
    ) THEN RETURN QUERY SELECT 'leader',target; RETURN; END IF;
    IF EXISTS (SELECT FROM __app__.at_tm2_events e WHERE e.id<>target AND
        ((lower(btrim(e.name))=lower(proposed.name) AND e.starts_at=proposed.starts_at)
          OR (e.creation_name=lower(proposed.name) AND e.creation_start=proposed.starts_at))) THEN
        RETURN QUERY SELECT 'duplicate',target; RETURN;
    END IF;
    IF EXISTS (SELECT FROM __app__.at_tm2_events e WHERE e.id<>target AND e.state<>'cancelled'
        AND e.leader_user_id=proposed.leader_user_id AND e.starts_at<proposed.ends_at AND e.ends_at>proposed.starts_at) THEN
        RETURN QUERY SELECT 'overlap',target; RETURN;
    END IF;
    IF operation='preview' THEN RETURN QUERY SELECT 'ready',target; RETURN; END IF;
    IF operation='create' THEN
        INSERT INTO __app__.at_tm2_events(name,description,location,trip_type_id,starts_at,ends_at,time_zone,leader_user_id,planning_group_id,
            committee_group_id,capacity,booking_opens_at,booking_closes_at,cancellation_cutoff_at,
            cancellation_penalty_bps,response_retention_months,creation_name,creation_start)
        VALUES (proposed.name,proposed.description,proposed.location,proposed.trip_type_id,proposed.starts_at,proposed.ends_at,proposed.time_zone,
            proposed.leader_user_id,proposed.planning_group_id,proposed.committee_group_id,proposed.capacity,
            proposed.booking_opens_at,proposed.booking_closes_at,proposed.cancellation_cutoff_at,
            proposed.cancellation_penalty_bps,proposed.response_retention_months,lower(proposed.name),proposed.starts_at)
        RETURNING id INTO trip_id;
        result := 'created'; RETURN NEXT; RETURN;
    END IF;
    moving := (previous.starts_at,previous.ends_at,previous.time_zone)
        IS DISTINCT FROM (proposed.starts_at,proposed.ends_at,proposed.time_zone);
    IF __app__.event_has_bookings(target) THEN
        RETURN QUERY SELECT 'booked',target; RETURN;
    END IF;
    IF previous.state='published' AND moving AND proposed.booking_closes_at<=statement_timestamp() THEN
        RETURN QUERY SELECT 'closed',target; RETURN;
    END IF;
    UPDATE __app__.at_tm2_events SET name=proposed.name,description=proposed.description,
        location=proposed.location,trip_type_id=proposed.trip_type_id,
        leader_user_id=proposed.leader_user_id,planning_group_id=proposed.planning_group_id,
        committee_group_id=proposed.committee_group_id,capacity=proposed.capacity,
        starts_at=proposed.starts_at,ends_at=proposed.ends_at,time_zone=proposed.time_zone,
        booking_opens_at=proposed.booking_opens_at,booking_closes_at=proposed.booking_closes_at,
        cancellation_cutoff_at=proposed.cancellation_cutoff_at,cancellation_penalty_bps=proposed.cancellation_penalty_bps,
        response_retention_months=proposed.response_retention_months,version=version+1 WHERE id=target;
    IF moving THEN
        -- Lock products in the same order as checkout. Reuse all date,
        -- direct-hire, hold and variant checks. Any conflict rolls back this edit.
        PERFORM p.id FROM __app__.at_tm2_products p JOIN __app__.at_tm2_event_products a ON p.id=a.product_id
            WHERE a.event_id=target ORDER BY p.id FOR UPDATE OF p;
        FOR assignment IN
            SELECT a.product_id,a.required_per_participant,array_agg(v.variant_id ORDER BY v.variant_id) AS variants
            FROM __app__.at_tm2_event_products a JOIN __app__.at_tm2_event_variants v USING(event_id,product_id)
            WHERE a.event_id=target GROUP BY a.product_id,a.required_per_participant ORDER BY a.product_id
        LOOP
            DELETE FROM __app__.at_tm2_event_reserved_dates WHERE event_id=target AND product_id=assignment.product_id;
            DELETE FROM __app__.at_tm2_event_variants WHERE event_id=target AND product_id=assignment.product_id;
            DELETE FROM __app__.at_tm2_event_products WHERE event_id=target AND product_id=assignment.product_id;
            IF __app__.reserve_event_product(target,assignment.product_id,assignment.variants,assignment.required_per_participant)<1 THEN
                RAISE EXCEPTION 'Invalid reservation dates' USING ERRCODE='23P01';
            END IF;
        END LOOP;
    END IF;
    RETURN QUERY SELECT 'updated',target;
EXCEPTION WHEN exclusion_violation OR unique_violation THEN
    RETURN QUERY SELECT 'stock',target;
END
$fn$;
REVOKE ALL ON FUNCTION __app__.plan_event(text,bigint,bigint,jsonb) FROM PUBLIC;
$ddl$,'__app__',app);

    SELECT oid,prosrc INTO STRICT routine,body FROM pg_proc
        WHERE pronamespace=current_schema()::regnamespace AND proname='publish_event'
          AND proowner=current_user::regrole AND proconfig=ARRAY['search_path=pg_catalog'];
    updated := replace(body,'IF event_record.booking_closes_at <= statement_timestamp() THEN',
        $checks$IF event_record.trip_type_id IS NULL OR btrim(event_record.location)=''
            OR event_record.booking_closes_at <= statement_timestamp() THEN$checks$);
    IF updated=body THEN RAISE EXCEPTION 'Unexpected publication routine'; END IF;
    EXECUTE replace(pg_get_functiondef(routine),body,updated);

    -- Keep the existing booking stock transaction and its 'capacity' outcome.
    -- Concurrent checkouts for different products on one event share the limit.
    SELECT oid,prosrc INTO STRICT routine,body FROM pg_proc
        WHERE pronamespace=current_schema()::regnamespace AND proname='claim_booking_stock'
          AND proowner=current_user::regrole AND proconfig=ARRAY['search_path=pg_catalog'];
    updated := replace(body,'    PERFORM product.id FROM '||app||'.at_tm2_products AS product',
        replace($capacity$    IF booking_record.event_id IS NOT NULL THEN
        PERFORM pg_advisory_xact_lock(booking_record.event_id);
        IF EXISTS (
            SELECT FROM __app__.at_tm2_events e
            WHERE e.id=booking_record.event_id AND e.capacity IS NOT NULL AND e.capacity < (
                SELECT count(*) FROM __app__.at_tm2_participants p
                JOIN __app__.at_tm2_bookings b ON b.id=p.booking_id
                WHERE b.event_id=e.id AND p.cancelled_at IS NULL
                  AND (b.id=requested_booking OR b.state IN ('held','confirmed'))
            )
        ) THEN RETURN 'capacity'; END IF;
    END IF;
    PERFORM product.id FROM __app__.at_tm2_products AS product$capacity$,'__app__',app));
    IF updated=body THEN RAISE EXCEPTION 'Unexpected stock reservation routine'; END IF;
    EXECUTE replace(pg_get_functiondef(routine),body,updated);
END
$migration$;
