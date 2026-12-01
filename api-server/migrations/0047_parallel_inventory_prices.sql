DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_inventory_variants (
            id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            inventory_id integer NOT NULL REFERENCES %1$I.at_inventory(id),
            name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
            charging_unit text NOT NULL CHECK (charging_unit IN ('night','day','week')),
            member_only boolean NOT NULL DEFAULT false,
            UNIQUE (inventory_id,id)
        );
    $ddl$,namespace);
    EXECUTE format('CREATE UNIQUE INDEX ON %I.at_inventory_variants(inventory_id,lower(name))',namespace);
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_inventory_variant_prices (
            variant_id integer NOT NULL REFERENCES %1$I.at_inventory_variants(id),
            effective_on date NOT NULL,
            amount_minor bigint NOT NULL CHECK (amount_minor BETWEEN 0 AND 10000000),
            PRIMARY KEY (variant_id,effective_on)
        );
    $ddl$,namespace);
END;
$migration$;
