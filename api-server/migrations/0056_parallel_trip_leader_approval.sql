DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        ALTER TABLE %1$I.at_trips ADD COLUMN leader_approval boolean NOT NULL DEFAULT false,
            ADD CHECK (NOT leader_approval OR paid_entry);
        ALTER TABLE %1$I.at_booking_orders
            DROP CONSTRAINT at_inventory_reservations_status_check,
            ADD CONSTRAINT booking_order_status CHECK
                (status IN ('awaiting_approval','declined','draft','pending_payment','confirmed','cancelled')),
            ADD CHECK (status NOT IN ('awaiting_approval','declined') OR trip_entry),
            ADD COLUMN reviewed_by integer REFERENCES %2$I.st_users(id),
            ADD COLUMN reviewed_at timestamptz;
        CREATE INDEX ON %1$I.at_booking_orders (trip_id,id) WHERE status='awaiting_approval';
    $ddl$,namespace,current_schema());
END;
$migration$;
