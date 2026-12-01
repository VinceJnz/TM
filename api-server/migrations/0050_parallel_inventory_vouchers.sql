DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_inventory_vouchers (
            id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            code text NOT NULL UNIQUE CHECK (code ~ '^[A-Z0-9_-]{1,40}$'),
            variant_id integer REFERENCES %1$I.at_inventory_variants(id),
            fixed_minor bigint CHECK (fixed_minor BETWEEN 1 AND 10000000),
            percent integer CHECK (percent BETWEEN 1 AND 100),
            max_uses integer NOT NULL CHECK (max_uses BETWEEN 1 AND 10000),
            expires_on date NOT NULL,
            CHECK (num_nonnulls(fixed_minor,percent)=1)
        );
        ALTER TABLE %1$I.at_inventory_reservations
            ADD COLUMN voucher_id integer REFERENCES %1$I.at_inventory_vouchers(id),
            ADD COLUMN discount_minor bigint NOT NULL DEFAULT 0 CHECK (discount_minor>=0),
            ADD CHECK (voucher_id IS NOT NULL OR discount_minor=0);
        CREATE TABLE %1$I.at_inventory_voucher_uses (
            reservation_id integer PRIMARY KEY REFERENCES %1$I.at_inventory_reservations(id),
            voucher_id integer NOT NULL REFERENCES %1$I.at_inventory_vouchers(id),
            state text NOT NULL CHECK (state IN ('held','redeemed','released'))
        );
        CREATE INDEX ON %1$I.at_inventory_voucher_uses(voucher_id,state);
    $ddl$,namespace);
END;
$migration$;

INSERT INTO et_resource(name)
SELECT 'bookingV2Vouchers' WHERE NOT EXISTS
(SELECT 1 FROM et_resource WHERE lower(name)='bookingv2vouchers');

INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT g.id,r.id,m.id,s.id
FROM st_group g CROSS JOIN et_resource r CROSS JOIN et_access_level m CROSS JOIN et_access_scope s
WHERE g.system_key IN ('admin','sysadmin') AND lower(r.name)='bookingv2vouchers'
  AND lower(m.name) IN ('get','post') AND lower(s.name)='any'
ON CONFLICT DO NOTHING;
