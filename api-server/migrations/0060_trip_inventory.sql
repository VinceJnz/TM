DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        ALTER TABLE %1$I.at_inventory_variants ADD COLUMN description_choices jsonb
            CHECK (description_choices IS NULL OR jsonb_typeof(description_choices)='object');
        ALTER TABLE %1$I.at_booking_orders ADD COLUMN guest_id integer REFERENCES %2$I.st_users(id),
            ADD COLUMN guest_member_status_id integer, ADD COLUMN guest_age_group_id integer,
            ADD CHECK ((guest_id IS NULL AND guest_member_status_id IS NULL AND guest_age_group_id IS NULL)
                OR (guest_id IS NOT NULL AND trip_id IS NOT NULL AND inventory_id IS NOT NULL));
        CREATE TABLE %1$I.at_trip_inventory_variants (
            trip_id integer NOT NULL REFERENCES %1$I.at_trips(id),
            variant_id integer NOT NULL REFERENCES %1$I.at_inventory_variants(id),
            member_status_id integer REFERENCES %2$I.et_member_status(id),
            age_group_id integer REFERENCES %2$I.et_user_age_groups(id),
            allocation_id integer REFERENCES %1$I.at_lodge_allocations(id),
            PRIMARY KEY (trip_id,variant_id)
        );
        CREATE TABLE %1$I.at_trip_inventory_selections (
            trip_id integer NOT NULL REFERENCES %1$I.at_trips(id),
            booker_id integer NOT NULL REFERENCES %2$I.st_users(id),
            guest_id integer NOT NULL REFERENCES %2$I.st_users(id),
            inventory_id integer NOT NULL,
            variant_id integer NOT NULL,
            arrival date NOT NULL,
            departure date NOT NULL CHECK (departure>arrival),
            units integer NOT NULL CHECK (units BETWEEN 1 AND 10000),
            preview_minor bigint NOT NULL CHECK (preview_minor>=0),
            FOREIGN KEY (inventory_id,variant_id) REFERENCES %1$I.at_inventory_variants(inventory_id,id),
            PRIMARY KEY (trip_id,booker_id,guest_id,inventory_id,arrival,departure)
        );
    $ddl$,namespace,current_schema());
END;
$migration$;
