-- Keep the former new-trip default until an administrator sets the club rate.
-- Existing trips and booked cancellation terms retain their own percentages.
ALTER TABLE at_tm2_booking_policy
    ADD COLUMN cancellation_penalty_bps integer NOT NULL DEFAULT 0
    CHECK (cancellation_penalty_bps BETWEEN 0 AND 10000);

-- Resolve an omitted penalty in the same transaction as the trip write.
-- Explicit zero is a valid override. Edits retain the locked trip's rate.
DO $migration$
DECLARE
    app text := quote_ident(current_schema());
    routine oid;
    body text;
    updated text;
    assignment text := 'proposed := jsonb_populate_record(NULL::' || app || '.at_tm2_events,input);';
BEGIN
    SELECT oid,prosrc INTO STRICT routine,body FROM pg_proc
        WHERE pronamespace=current_schema()::regnamespace AND proname='plan_event'
          AND proowner=current_user::regrole AND proconfig=ARRAY['search_path=pg_catalog'];
    updated := replace(body,assignment,assignment || replace($policy$
    proposed.cancellation_penalty_bps := coalesce(proposed.cancellation_penalty_bps,
        previous.cancellation_penalty_bps,
        (SELECT cancellation_penalty_bps FROM __app__.at_tm2_booking_policy WHERE singleton));$policy$,'__app__',app));
    IF updated=body THEN RAISE EXCEPTION 'Unexpected trip planning routine'; END IF;
    EXECUTE replace(pg_get_functiondef(routine),body,updated);
END
$migration$;
