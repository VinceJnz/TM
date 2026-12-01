DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format('ALTER TABLE %I.trips RENAME TO at_trips', namespace);
    EXECUTE format('ALTER TABLE %I.attendance RENAME TO at_trip_attendance', namespace);
    EXECUTE format('ALTER TABLE %I.at_trips RENAME COLUMN trip_date TO start_date', namespace);
    EXECUTE format('ALTER TABLE %I.at_trips ADD COLUMN end_date date', namespace);
    EXECUTE format('UPDATE %I.at_trips SET end_date=start_date', namespace);
    EXECUTE format('ALTER TABLE %I.at_trips ALTER COLUMN end_date SET NOT NULL, ADD CHECK (end_date>=start_date)', namespace);
END;
$migration$;
