DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_inventory_reservations (
            id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            owner_id integer NOT NULL REFERENCES %2$I.st_users(id),
            inventory_id integer NOT NULL,
            variant_id integer NOT NULL,
            allocation_id integer REFERENCES %1$I.at_lodge_allocations(id),
            trip_id integer REFERENCES %1$I.at_trips(id),
            arrival date NOT NULL,
            departure date NOT NULL CHECK (departure>arrival AND departure-arrival<=366),
            units integer NOT NULL CHECK (units BETWEEN 1 AND 10000),
            inventory_name text NOT NULL,
            variant_name text NOT NULL,
            charging_unit text NOT NULL CHECK (charging_unit IN ('night','day','week')),
            total_minor bigint NOT NULL CHECK (total_minor>=0),
            status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_payment','confirmed','cancelled')),
            expires_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP+interval '30 minutes',
            created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
            FOREIGN KEY (inventory_id,variant_id) REFERENCES %1$I.at_inventory_variants(inventory_id,id)
        );
        CREATE TABLE %1$I.at_inventory_quote_lines (
            reservation_id integer NOT NULL REFERENCES %1$I.at_inventory_reservations(id),
            charge_on date NOT NULL,
            unit_price_minor bigint NOT NULL CHECK (unit_price_minor>=0),
            PRIMARY KEY (reservation_id,charge_on)
        );
        CREATE INDEX ON %1$I.at_inventory_reservations (owner_id,id);
        CREATE INDEX ON %1$I.at_inventory_reservations (inventory_id,arrival,departure)
            WHERE status IN ('confirmed','pending_payment');
    $ddl$,namespace,current_schema());
END;
$migration$;

INSERT INTO et_resource(name)
SELECT 'bookingV2Reservations' WHERE NOT EXISTS
(SELECT 1 FROM et_resource WHERE lower(name)='bookingv2reservations');

INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT g.id,r.id,m.id,s.id
FROM st_group g CROSS JOIN et_resource r CROSS JOIN et_access_level m CROSS JOIN et_access_scope s
WHERE g.system_key IN ('user','admin','sysadmin') AND lower(r.name)='bookingv2reservations'
  AND lower(m.name) IN ('get','post','delete') AND lower(s.name)='own'
ON CONFLICT DO NOTHING;
