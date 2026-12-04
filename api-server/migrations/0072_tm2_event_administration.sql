DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
    shared text := quote_ident(current_schema());
BEGIN
    EXECUTE replace(replace($ddl$
ALTER TABLE __tm2__.events ADD COLUMN response_retention_months integer NOT NULL DEFAULT 6
    CHECK (response_retention_months > 0);

CREATE FUNCTION __tm2__.create_event_draft(
    event_name text, event_description text, leader_id integer, committee_id integer,
    start_time timestamptz, end_time timestamptz, zone_name text,
    opens_at timestamptz, closes_at timestamptz, cutoff_at timestamptz, penalty_bps integer,
    retention_months integer
)
RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $create$
DECLARE
    starts_on date;
    event_id bigint;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_timezone_names WHERE name = zone_name) THEN
        RETURN NULL;
    END IF;
    starts_on := (start_time AT TIME ZONE zone_name)::date;
    IF NOT EXISTS (
        SELECT 1 FROM __shared__.st_users AS account
        JOIN __shared__.et_member_status AS membership ON membership.id = account.member_status_id
        JOIN __shared__.et_user_account_status AS status ON status.id = account.user_account_status_id
        WHERE account.id = leader_id AND lower(membership.status) = 'member' AND lower(status.status) = 'active'
          AND (account.membership_validity @> starts_on OR EXISTS (
              SELECT 1 FROM __tm2__.membership_terms AS term
              WHERE term.user_id = account.id AND term.revoked_at IS NULL AND term.valid_dates @> starts_on
          ))
    ) OR NOT EXISTS (SELECT 1 FROM __shared__.st_group WHERE id = committee_id) THEN
        RETURN NULL;
    END IF;

    INSERT INTO __tm2__.events
        (name, description, leader_user_id, committee_group_id, starts_at, ends_at, time_zone,
         booking_opens_at, booking_closes_at, cancellation_cutoff_at, cancellation_penalty_bps, response_retention_months)
    VALUES (event_name, event_description, leader_id, committee_id, start_time, end_time, zone_name,
        opens_at, closes_at, cutoff_at, penalty_bps, retention_months)
    RETURNING id INTO event_id;
    RETURN event_id;
END
$create$;

ALTER FUNCTION __tm2__.reserve_event_product(bigint,bigint,bigint[],boolean) SECURITY DEFINER;
REVOKE EXECUTE ON FUNCTION __tm2__.create_event_draft(text,text,integer,integer,timestamptz,timestamptz,text,timestamptz,timestamptz,timestamptz,integer,integer) FROM PUBLIC;
$ddl$, '__tm2__', ns), '__shared__', shared);
END
$migration$;

INSERT INTO et_resource (name)
SELECT 'tm2Events'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name) = 'tm2events');

INSERT INTO st_group_resource (group_id, resource_id, access_level_id, access_scope_id)
SELECT groups.id, resource.id, method.id, scope.id
FROM st_group AS groups
CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method
CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('admin', 'sysadmin')
  AND lower(resource.name) = 'tm2events'
  AND lower(method.name) IN ('get', 'post')
  AND lower(scope.name) = 'any'
ON CONFLICT DO NOTHING;
