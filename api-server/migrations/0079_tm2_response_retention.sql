DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
BEGIN
    EXECUTE replace(replace($ddl$
CREATE TABLE __tm2__.event_response_holds (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id bigint NOT NULL REFERENCES __tm2__.events(id),
    opened_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    opened_by integer NOT NULL REFERENCES __shared__.st_users(id),
    closed_at timestamptz,
    closed_by integer REFERENCES __shared__.st_users(id),
    CHECK ((closed_at IS NULL) = (closed_by IS NULL))
);
CREATE UNIQUE INDEX event_response_one_open_hold
    ON __tm2__.event_response_holds (event_id) WHERE closed_at IS NULL;
CREATE INDEX participant_answers_by_booking ON __tm2__.participant_answers (booking_id, participant_id);

CREATE FUNCTION __tm2__.event_response_deadline(
    event_end timestamptz, event_zone text, retention_months integer
)
RETURNS timestamptz LANGUAGE sql STABLE
SET search_path = pg_catalog
AS $deadline$
    SELECT ((event_end AT TIME ZONE event_zone) + make_interval(months => retention_months)) AT TIME ZONE event_zone;
$deadline$;

CREATE FUNCTION __tm2__.event_response_committee(committee integer, actor integer)
RETURNS boolean LANGUAGE sql STABLE
SET search_path = pg_catalog
AS $committee$
    SELECT EXISTS (SELECT 1 FROM __shared__.st_user_group WHERE group_id = committee AND user_id = actor);
$committee$;

CREATE FUNCTION __tm2__.accessible_response_events(actor integer)
RETURNS TABLE (id bigint, name text, ends_at timestamptz, retain_until timestamptz, dispute_open boolean,
    can_manage_dispute boolean)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $events$
    SELECT event.id, event.name, event.ends_at, retention.deadline, hold.id IS NOT NULL, role.committee
    FROM __tm2__.events AS event
    CROSS JOIN LATERAL (SELECT __tm2__.event_response_deadline(
        event.ends_at,event.time_zone,event.response_retention_months) AS deadline) AS retention
    CROSS JOIN LATERAL (SELECT __tm2__.event_response_committee(event.committee_group_id,actor) AS committee) AS role
    LEFT JOIN __tm2__.event_response_holds AS hold ON hold.event_id=event.id AND hold.closed_at IS NULL
    WHERE event.state IN ('published','cancelled')
      AND (CASE WHEN statement_timestamp() < event.ends_at THEN event.leader_user_id = actor ELSE role.committee END)
      AND (statement_timestamp() < retention.deadline OR hold.id IS NOT NULL);
$events$;

CREATE FUNCTION __tm2__.read_event_responses(requested_event bigint, actor integer, after_id bigint, batch_size integer)
RETURNS TABLE (
    participant_id bigint, display_name text, questionnaire_revision_id bigint, questions jsonb, answers jsonb
)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $read$
DECLARE
    event_end timestamptz;
BEGIN
    SELECT ends_at INTO event_end FROM __tm2__.events WHERE id=requested_event FOR SHARE;
    IF NOT FOUND OR NOT EXISTS (SELECT 1 FROM __tm2__.accessible_response_events(actor) WHERE id=requested_event) THEN
        RAISE EXCEPTION 'Event responses unavailable' USING ERRCODE='42501';
    END IF;
    RETURN QUERY
    WITH selected AS MATERIALIZED (
        SELECT answer.participant_id, person.display_name, answer.questionnaire_revision_id, revision.questions, answer.answers
        FROM __tm2__.participant_answers AS answer
        JOIN __tm2__.bookings AS booking ON booking.id=answer.booking_id
        JOIN __tm2__.participants AS person ON person.id=answer.participant_id
        JOIN __tm2__.questionnaire_revisions AS revision ON revision.id=answer.questionnaire_revision_id
        WHERE booking.event_id=requested_event AND answer.participant_id>after_id
          AND (booking.state='confirmed' OR (booking.state='cancelled' AND person.cancelled_at IS NOT NULL))
          AND (statement_timestamp() >= event_end OR person.cancelled_at IS NULL)
        ORDER BY answer.participant_id
        LIMIT greatest(1,least(batch_size,100))
    ), audited AS (
        INSERT INTO __tm2__.answer_access_log AS log (participant_id,actor_user_id)
        SELECT selected.participant_id, actor FROM selected
        RETURNING log.participant_id
    )
    SELECT selected.participant_id,selected.display_name,selected.questionnaire_revision_id,selected.questions,selected.answers
    FROM selected JOIN audited USING (participant_id) ORDER BY selected.participant_id;
END
$read$;

CREATE FUNCTION __tm2__.set_event_response_hold(requested_event bigint, actor integer, open_dispute boolean)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $hold$
DECLARE
    event_record __tm2__.events%ROWTYPE;
BEGIN
    SELECT * INTO event_record FROM __tm2__.events AS event WHERE event.id=requested_event
      AND event.state IN ('published','cancelled') FOR UPDATE;
    IF NOT FOUND OR NOT __tm2__.event_response_committee(event_record.committee_group_id,actor) THEN
        RETURN false;
    END IF;
    IF open_dispute THEN
        IF statement_timestamp() >= __tm2__.event_response_deadline(
            event_record.ends_at,event_record.time_zone,event_record.response_retention_months) THEN
            RETURN EXISTS (
                SELECT 1 FROM __tm2__.event_response_holds WHERE event_id=requested_event AND closed_at IS NULL
            );
        END IF;
        INSERT INTO __tm2__.event_response_holds (event_id,opened_by)
        VALUES (requested_event,actor) ON CONFLICT (event_id) WHERE closed_at IS NULL DO NOTHING;
    ELSE
        UPDATE __tm2__.event_response_holds SET closed_at=statement_timestamp(),closed_by=actor
        WHERE event_id=requested_event AND closed_at IS NULL;
    END IF;
    RETURN true;
END
$hold$;

CREATE FUNCTION __tm2__.purge_expired_event_responses(batch_size integer)
RETURNS integer LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $purge$
DECLARE
    event_reference bigint;
    deleted integer;
    total integer := 0;
    maximum integer := greatest(1,least(batch_size,1000));
BEGIN
    FOR event_reference IN
        SELECT event.id FROM __tm2__.events AS event
        WHERE statement_timestamp() >= __tm2__.event_response_deadline(
            event.ends_at,event.time_zone,event.response_retention_months)
          AND NOT EXISTS (
              SELECT 1 FROM __tm2__.event_response_holds AS hold WHERE hold.event_id=event.id AND hold.closed_at IS NULL
          )
          AND EXISTS (
              SELECT 1 FROM __tm2__.bookings AS booking
              JOIN __tm2__.participant_answers AS answer ON answer.booking_id=booking.id WHERE booking.event_id=event.id
          )
        ORDER BY event.id LIMIT maximum FOR UPDATE OF event SKIP LOCKED
    LOOP
        IF NOT EXISTS (SELECT 1 FROM __tm2__.event_response_holds WHERE event_id=event_reference AND closed_at IS NULL) THEN
            DELETE FROM __tm2__.participant_answers AS answer
            WHERE answer.participant_id IN (
                SELECT existing.participant_id FROM __tm2__.participant_answers AS existing
                JOIN __tm2__.bookings AS booking ON booking.id=existing.booking_id
                WHERE booking.event_id=event_reference ORDER BY existing.participant_id LIMIT maximum-total
            );
            GET DIAGNOSTICS deleted = ROW_COUNT;
            total := total + deleted;
            EXIT WHEN total >= maximum;
        END IF;
    END LOOP;
    RETURN total;
END
$purge$;

REVOKE EXECUTE ON FUNCTION __tm2__.event_response_deadline(timestamptz,text,integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.event_response_committee(integer,integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.accessible_response_events(integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.read_event_responses(bigint,integer,bigint,integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.set_event_response_hold(bigint,integer,boolean) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.purge_expired_event_responses(integer) FROM PUBLIC;
$ddl$, '__tm2__', ns), '__shared__', quote_ident(current_schema()));
END
$migration$;

INSERT INTO et_resource (name)
SELECT 'tm2EventResponses'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name)='tm2eventresponses');

INSERT INTO st_group_resource (group_id,resource_id,access_level_id,access_scope_id)
SELECT groups.id,resource.id,method.id,scope.id
FROM st_group AS groups CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('user','admin','sysadmin') AND lower(resource.name)='tm2eventresponses'
  AND lower(method.name) IN ('get','put') AND lower(scope.name)='own'
ON CONFLICT DO NOTHING;
