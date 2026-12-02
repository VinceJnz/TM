DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        ALTER TABLE %1$I.at_trips
            ADD COLUMN published boolean NOT NULL DEFAULT true,
            ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK (version > 0);
    $ddl$, namespace);
END;
$migration$;
