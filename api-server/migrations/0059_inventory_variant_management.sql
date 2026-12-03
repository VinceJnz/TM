DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        ALTER TABLE %1$I.at_inventory_variants
            ADD COLUMN retired boolean NOT NULL DEFAULT false,
            ADD COLUMN sku text CHECK (sku IS NULL OR length(btrim(sku)) BETWEEN 1 AND 80),
            ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK (version > 0);
        DROP INDEX %1$I.at_inventory_variants_inventory_id_lower_idx;
        CREATE UNIQUE INDEX ON %1$I.at_inventory_variants(inventory_id,lower(name)) WHERE NOT retired AND sku IS NULL;
        CREATE UNIQUE INDEX inventory_variant_sku_unique ON %1$I.at_inventory_variants(lower(sku)) WHERE NOT retired AND sku IS NOT NULL;
        ALTER TABLE %1$I.at_inventory_variant_prices ADD COLUMN published boolean NOT NULL DEFAULT true,
            ADD COLUMN season_start_day integer, ADD COLUMN season_length integer,
            ADD CHECK ((season_start_day IS NULL AND season_length IS NULL) OR
                (season_start_day IS NOT NULL AND season_length IS NOT NULL AND
                 season_start_day BETWEEN 1 AND 365 AND season_length BETWEEN 1 AND 365));
        UPDATE %1$I.at_inventory_variant_prices p SET season_start_day=e.start_day,season_length=e.length
            FROM %1$I.at_inventory_variants v JOIN %2$I.et_seasons e ON e.id=v.season_id
            WHERE p.variant_id=v.id AND e.start_day BETWEEN 1 AND 365 AND e.length BETWEEN 1 AND 365;
        CREATE FUNCTION %1$I.inventory_rate_covers(booked_on date, start_day integer, duration integer)
          RETURNS boolean LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $range$
            SELECT start_day IS NULL OR (EXTRACT(DOY FROM make_date(2001,EXTRACT(MONTH FROM booked_on)::integer,
              CASE WHEN EXTRACT(MONTH FROM booked_on)=2 THEN LEAST(28,EXTRACT(DAY FROM booked_on)::integer)
              ELSE EXTRACT(DAY FROM booked_on)::integer END))::integer-start_day+365) %% 365 < duration;
          $range$;
        CREATE FUNCTION %1$I.protect_published_inventory_rate() RETURNS trigger LANGUAGE plpgsql AS $guard$
        BEGIN
            IF OLD.published THEN
                RAISE EXCEPTION 'published inventory rates are immutable' USING ERRCODE = '23514';
            END IF;
            IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
            RETURN NEW;
        END;
        $guard$;
        CREATE TRIGGER protect_published_inventory_rate BEFORE UPDATE OR DELETE ON %1$I.at_inventory_variant_prices
            FOR EACH ROW EXECUTE FUNCTION %1$I.protect_published_inventory_rate();
    $ddl$,namespace,current_schema());
END;
$migration$;
