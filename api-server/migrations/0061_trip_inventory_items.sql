DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_trip_inventory (
            trip_id integer NOT NULL REFERENCES %1$I.at_trips(id),
            inventory_id integer NOT NULL REFERENCES %1$I.at_inventory(id),
            PRIMARY KEY (trip_id,inventory_id)
        );

        INSERT INTO %1$I.at_trip_inventory(trip_id,inventory_id)
        SELECT DISTINCT offer.trip_id,variant.inventory_id
        FROM %1$I.at_trip_inventory_variants offer
        JOIN %1$I.at_inventory_variants variant ON variant.id=offer.variant_id;

        COMMENT ON TABLE %1$I.at_trip_inventory_variants IS
            'Historical per-variant offers before item-level trip inventory. Current offers use at_trip_inventory.';
    $ddl$,namespace);
END;
$migration$;
