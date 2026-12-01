DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        ALTER TABLE %1$I.at_trips ADD COLUMN paid_entry boolean NOT NULL DEFAULT false;
        CREATE TABLE %1$I.at_trip_entry_variants (
            id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            trip_id integer NOT NULL REFERENCES %1$I.at_trips(id),
            name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
            amount_minor bigint NOT NULL CHECK (amount_minor BETWEEN 0 AND 99999999)
        );
        CREATE UNIQUE INDEX ON %1$I.at_trip_entry_variants(trip_id,lower(name));
        ALTER TABLE %1$I.at_booking_orders
            ADD COLUMN trip_entry boolean NOT NULL DEFAULT false,
            DROP CONSTRAINT booking_order_subject,
            ADD CONSTRAINT booking_order_subject CHECK (
                (NOT trip_entry AND membership_plan_id IS NULL AND inventory_id IS NOT NULL AND variant_id IS NOT NULL AND
                    departure IS NOT NULL AND charging_unit IN ('day','week','night'))
                OR
                (NOT trip_entry AND membership_plan_id IS NOT NULL AND inventory_id IS NULL AND variant_id IS NULL AND
                    allocation_id IS NULL AND trip_id IS NULL AND units=1 AND
                    ((charging_unit='annual' AND departure IS NOT NULL) OR (charging_unit='lifetime' AND departure IS NULL)))
                OR
                (trip_entry AND trip_id IS NOT NULL AND membership_plan_id IS NULL AND inventory_id IS NULL AND
                    variant_id IS NULL AND allocation_id IS NULL AND departure IS NOT NULL AND charging_unit='entry')
            );
        CREATE TABLE %1$I.at_trip_order_people (
            order_id integer NOT NULL REFERENCES %1$I.at_booking_orders(id),
            person_id integer NOT NULL REFERENCES %2$I.st_users(id),
            entry_variant_id integer NOT NULL REFERENCES %1$I.at_trip_entry_variants(id),
            requirements_acknowledged boolean NOT NULL,
            PRIMARY KEY (order_id,person_id)
        );
        ALTER TABLE %1$I.at_trip_attendance ADD COLUMN order_id integer REFERENCES %1$I.at_booking_orders(id);
        CREATE INDEX ON %1$I.at_trip_attendance(order_id) WHERE order_id IS NOT NULL;
    $ddl$,namespace,current_schema());
END;
$migration$;
