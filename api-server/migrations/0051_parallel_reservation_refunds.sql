DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_reservation_refunds (
            provider_id text PRIMARY KEY,
            checkout_id text NOT NULL REFERENCES %1$I.at_reservation_payments(checkout_id),
            amount_minor bigint NOT NULL CHECK (amount_minor>0),
            actor_id integer NOT NULL REFERENCES %2$I.st_users(id),
            recorded_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
        );
        CREATE INDEX ON %1$I.at_reservation_refunds(checkout_id);
        ALTER TABLE %1$I.at_inventory_reservations ADD COLUMN refunded_minor bigint DEFAULT 0 NOT NULL
            CHECK (refunded_minor BETWEEN 0 AND total_minor);
    $ddl$,namespace,current_schema());
END;
$migration$;

INSERT INTO et_resource(name)
SELECT 'bookingV2Finance' WHERE NOT EXISTS
(SELECT 1 FROM et_resource WHERE lower(name)='bookingv2finance');

INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT g.id,r.id,m.id,s.id
FROM st_group g CROSS JOIN et_resource r CROSS JOIN et_access_level m CROSS JOIN et_access_scope s
WHERE g.system_key IN ('admin','sysadmin') AND lower(r.name)='bookingv2finance'
  AND lower(m.name) IN ('get','post') AND lower(s.name)='any'
ON CONFLICT DO NOTHING;
