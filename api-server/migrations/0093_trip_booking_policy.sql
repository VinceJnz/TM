-- A null opening means that the booking window starts at publication.
-- Existing trips retain their dates. Only unpublished records can omit the opening.
CREATE TABLE at_tm2_booking_policy (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    open_days integer CHECK (open_days BETWEEN 1 AND 3660),
    close_days integer NOT NULL CHECK (close_days BETWEEN 0 AND 3660),
    cutoff_days integer NOT NULL CHECK (cutoff_days BETWEEN 0 AND 3660),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    modified_by integer REFERENCES st_users(id),
    modified_at timestamptz,
    CHECK (open_days > close_days)
);
INSERT INTO at_tm2_booking_policy(open_days,close_days,cutoff_days) VALUES(NULL,5,5);

ALTER TABLE at_tm2_events
    ALTER COLUMN booking_opens_at DROP NOT NULL,
    ADD CONSTRAINT published_opening CHECK (state <> 'published' OR booking_opens_at IS NOT NULL);

DO $migration$
DECLARE
    routine oid;
    body text;
    updated text;
BEGIN
    SELECT oid,prosrc INTO STRICT routine,body FROM pg_proc
        WHERE pronamespace=current_schema()::regnamespace AND proname='publish_event'
          AND proowner=current_user::regrole AND proconfig=ARRAY['search_path=pg_catalog'];
    updated := replace(body,$old$SET state = 'published', questionnaire_revision_id = requested_revision$old$,
        $new$SET state = 'published', booking_opens_at = coalesce(booking_opens_at,statement_timestamp()),
        questionnaire_revision_id = requested_revision$new$);
    IF updated=body THEN RAISE EXCEPTION 'Unexpected publication routine'; END IF;
    EXECUTE replace(pg_get_functiondef(routine),body,updated);

    -- A published trip has already opened or has a scheduled opening.
    SELECT oid,prosrc INTO STRICT routine,body FROM pg_proc
        WHERE pronamespace=current_schema()::regnamespace AND proname='plan_event'
          AND proowner=current_user::regrole AND proconfig=ARRAY['search_path=pg_catalog'];
    updated := replace(body,$old$IF previous.state='published' AND moving AND proposed.booking_closes_at<=statement_timestamp() THEN$old$,
        $new$IF previous.state='published' AND (proposed.booking_opens_at IS NULL
          OR (moving AND proposed.booking_closes_at<=statement_timestamp())) THEN$new$);
    IF updated=body THEN RAISE EXCEPTION 'Unexpected trip planning routine'; END IF;
    EXECUTE replace(pg_get_functiondef(routine),body,updated);
END
$migration$;
