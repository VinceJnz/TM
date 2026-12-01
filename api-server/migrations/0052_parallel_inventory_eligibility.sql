DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        ALTER TABLE %1$I.at_inventory_variants
            ADD COLUMN member_status_id integer REFERENCES %2$I.et_member_status(id),
            ADD COLUMN age_group_id integer REFERENCES %2$I.et_user_age_groups(id),
            ADD COLUMN season_id integer REFERENCES %2$I.et_seasons(id),
            ADD CHECK (NOT member_only OR member_status_id IS NULL);
    $ddl$,namespace,current_schema());
END;
$migration$;
