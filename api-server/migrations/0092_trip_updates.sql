-- The assigned leader can revise operational details and notify the group.
-- Dates, paid lines, cancellation terms and private answers are unchanged.
CREATE TABLE at_tm2_trip_updates (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id bigint NOT NULL REFERENCES at_tm2_events(id),
    sent_by integer NOT NULL REFERENCES st_users(id),
    sent_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    details text NOT NULL CHECK(length(btrim(details)) BETWEEN 1 AND 4000)
);
CREATE TABLE at_tm2_trip_replies (
    update_id bigint NOT NULL REFERENCES at_tm2_trip_updates(id),
    user_id integer NOT NULL REFERENCES st_users(id),
    response text CHECK(response IN ('accept','withdraw')),
    responded_at timestamptz,
    PRIMARY KEY(update_id,user_id)
);
CREATE INDEX trip_reply_inbox ON at_tm2_trip_replies(user_id,update_id);

DO $migration$
BEGIN
    EXECUTE replace($ddl$
CREATE FUNCTION __app__.trip_updates_for(actor integer)
RETURNS TABLE(id bigint, event_id bigint, name text, starts_at timestamptz, time_zone text,
    details text, sent_at timestamptz, version bigint, leader boolean, recipient boolean,
    response text, awaiting bigint, withdrawals jsonb)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fn$
    SELECT u.id,e.id,e.name,e.starts_at,e.time_zone,u.details,u.sent_at,e.version,e.leader_user_id=actor,
        r.user_id IS NOT NULL,r.response,
        CASE WHEN e.leader_user_id=actor THEN
          (SELECT count(*) FROM __app__.at_tm2_trip_replies a WHERE a.update_id=u.id AND a.response IS NULL)
        ELSE 0 END,
        CASE WHEN e.leader_user_id=actor THEN COALESCE((
          SELECT jsonb_agg(jsonb_build_object('id',p.id,'name',p.name) ORDER BY p.id)
          FROM __app__.at_tm2_trip_replies a JOIN __app__.st_users p ON p.id=a.user_id
          WHERE a.update_id=u.id AND a.response='withdraw'
        ),'[]'::jsonb) ELSE '[]'::jsonb END
    FROM __app__.at_tm2_events e JOIN __app__.at_tm2_trip_updates u ON u.event_id=e.id
    LEFT JOIN __app__.at_tm2_trip_replies r ON r.update_id=u.id AND r.user_id=actor
    WHERE e.state='published' AND e.ends_at>statement_timestamp() AND (e.leader_user_id=actor OR r.user_id IS NOT NULL)
$fn$;
REVOKE ALL ON FUNCTION __app__.trip_updates_for(integer) FROM PUBLIC;

CREATE FUNCTION __app__.respond_to_trip(target bigint, actor integer, expected bigint, change_id bigint,
    action text, message text)
RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE
    trip __app__.at_tm2_events%ROWTYPE;
    notice bigint;
BEGIN
    SELECT e.* INTO trip FROM __app__.at_tm2_events e
        WHERE e.id=target AND e.state='published' AND e.ends_at>statement_timestamp() FOR UPDATE;
    IF NOT FOUND OR NOT __app__.event_has_bookings(target) THEN RETURN 'missing'; END IF;
    IF action='notify' THEN
        IF trip.leader_user_id IS DISTINCT FROM actor THEN RETURN 'missing'; END IF;
        IF expected IS DISTINCT FROM trip.version OR message=trip.description THEN RETURN 'stale'; END IF;
        INSERT INTO __app__.at_tm2_trip_updates(event_id,sent_by,details) VALUES(target,actor,message)
            RETURNING id INTO notice;
        -- One in-app notice per account. The booker also represents their guests.
        INSERT INTO __app__.at_tm2_trip_replies(update_id,user_id)
        SELECT notice,who FROM (
            SELECT b.owner_user_id AS who FROM __app__.at_tm2_bookings b WHERE b.event_id=target AND b.state<>'cancelled'
            UNION
            SELECT p.user_id FROM __app__.at_tm2_bookings b JOIN __app__.at_tm2_participants p ON p.booking_id=b.id
            WHERE b.event_id=target AND b.state<>'cancelled' AND p.cancelled_at IS NULL AND p.user_id IS NOT NULL
        ) recipients;
        UPDATE __app__.at_tm2_events SET version=version+1,description=message WHERE id=target;
    ELSIF action IN ('accept','withdraw') THEN
        UPDATE __app__.at_tm2_trip_replies r SET response=action,responded_at=statement_timestamp()
        FROM __app__.at_tm2_trip_updates u WHERE u.event_id=target AND u.id=change_id
          AND r.user_id=actor AND r.update_id=u.id AND r.response IS NULL;
        IF NOT FOUND THEN RETURN 'missing'; END IF;
    ELSE RETURN 'missing';
    END IF;
    RETURN 'ok';
END
$fn$;
REVOKE ALL ON FUNCTION __app__.respond_to_trip(bigint,integer,bigint,bigint,text,text) FROM PUBLIC;
$ddl$,'__app__',quote_ident(current_schema()));
END
$migration$;
