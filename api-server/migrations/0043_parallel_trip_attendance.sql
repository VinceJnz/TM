DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
EXECUTE format('CREATE SCHEMA %I', namespace);

EXECUTE format($ddl$CREATE TABLE %1$I.trips (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title text NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 200),
    trip_date date NOT NULL,
    leader_id integer NOT NULL REFERENCES %2$I.st_users(id),
    requirements text NOT NULL CHECK (length(requirements) <= 4000)
)$ddl$, namespace, current_schema());

EXECUTE format($ddl$CREATE TABLE %1$I.attendance (
    trip_id integer NOT NULL REFERENCES %1$I.trips(id),
    user_id integer NOT NULL REFERENCES %2$I.st_users(id),
    confirmed_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (trip_id, user_id)
)$ddl$, namespace, current_schema());


END;
$migration$;
INSERT INTO et_resource(name)
SELECT name FROM (VALUES ('bookingV2'), ('bookingV2Organiser')) AS new_resource(name)
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(et_resource.name)=lower(new_resource.name));

INSERT INTO st_group_resource(group_id, resource_id, access_level_id, access_scope_id)
SELECT g.id, r.id, m.id, s.id
FROM st_group g
CROSS JOIN et_resource r
CROSS JOIN et_access_level m
CROSS JOIN et_access_scope s
WHERE (
    lower(r.name)='bookingv2' AND lower(m.name) IN ('get', 'post', 'delete')
    AND lower(s.name)='own' AND g.system_key IN ('user', 'admin', 'sysadmin')
) OR (
    lower(r.name)='bookingv2organiser' AND lower(m.name) IN ('get', 'post')
    AND lower(s.name)='any' AND g.system_key IN ('admin', 'sysadmin')
)
ON CONFLICT DO NOTHING;
