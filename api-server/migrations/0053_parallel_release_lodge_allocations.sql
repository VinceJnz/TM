DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format('ALTER TABLE %I.at_lodge_allocations ADD COLUMN released_at timestamptz',namespace);
    EXECUTE format('ALTER TABLE %I.at_lodge_allocations DROP CONSTRAINT at_lodge_allocations_inventory_id_trip_id_arrival_departure_key',namespace);
    EXECUTE format('CREATE UNIQUE INDEX ON %I.at_lodge_allocations(inventory_id,trip_id,arrival,departure) WHERE released_at IS NULL',namespace);
END;
$migration$;

INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT g.id,r.id,m.id,s.id
FROM st_group g CROSS JOIN et_resource r CROSS JOIN et_access_level m CROSS JOIN et_access_scope s
WHERE g.system_key IN ('admin','sysadmin') AND lower(r.name)='bookingv2inventory'
  AND lower(m.name)='delete' AND lower(s.name)='any'
ON CONFLICT DO NOTHING;
