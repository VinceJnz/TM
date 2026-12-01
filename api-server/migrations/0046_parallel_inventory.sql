DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        CREATE TABLE %I.at_inventory (
            id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            kind text NOT NULL CHECK (kind IN ('lodge','equipment')),
            name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
            units integer NOT NULL CHECK (units BETWEEN 1 AND 10000)
        );
    $ddl$, namespace);
    EXECUTE format('CREATE UNIQUE INDEX ON %I.at_inventory (kind,lower(name))', namespace);
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_lodge_allocations (
            id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            inventory_id integer NOT NULL REFERENCES %1$I.at_inventory(id),
            trip_id integer NOT NULL REFERENCES %1$I.at_trips(id),
            arrival date NOT NULL,
            departure date NOT NULL CHECK (departure>arrival AND departure-arrival<=366),
            beds integer NOT NULL CHECK (beds>0),
            UNIQUE (inventory_id,trip_id,arrival,departure)
        );
    $ddl$, namespace);
    EXECUTE format('CREATE INDEX ON %I.at_lodge_allocations (inventory_id,arrival,departure)', namespace);
END;
$migration$;

INSERT INTO et_resource(name)
SELECT 'bookingV2Inventory' WHERE NOT EXISTS
(SELECT 1 FROM et_resource WHERE lower(name)='bookingv2inventory');

INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT g.id,r.id,m.id,s.id
FROM st_group g CROSS JOIN et_resource r CROSS JOIN et_access_level m CROSS JOIN et_access_scope s
WHERE g.system_key IN ('admin','sysadmin') AND lower(r.name)='bookingv2inventory'
  AND lower(m.name) IN ('get','post') AND lower(s.name)='any'
ON CONFLICT DO NOTHING;
