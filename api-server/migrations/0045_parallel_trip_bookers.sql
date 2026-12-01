DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format('ALTER TABLE %I.at_trip_attendance ADD COLUMN booker_id integer REFERENCES %I.st_users(id)', namespace, current_schema());
    EXECUTE format('UPDATE %I.at_trip_attendance SET booker_id=user_id', namespace);
    EXECUTE format('ALTER TABLE %I.at_trip_attendance ALTER COLUMN booker_id SET NOT NULL', namespace);
    EXECUTE format('ALTER TABLE %I.at_trips ADD COLUMN max_participants integer CHECK (max_participants>0), ADD COLUMN require_acknowledgement boolean NOT NULL DEFAULT false', namespace);
    EXECUTE format('ALTER TABLE %I.at_trip_attendance ADD COLUMN requirements_acknowledged boolean NOT NULL DEFAULT false', namespace);
    EXECUTE format('CREATE INDEX ON %I.at_trip_attendance (trip_id,booker_id)', namespace);
END;
$migration$;
