DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_membership_plans (
            id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
            kind text NOT NULL CHECK (kind IN ('individual','couple','family','youth','life')),
            age_group_id integer REFERENCES %2$I.et_user_age_groups(id),
            CHECK (kind <> 'youth' OR age_group_id IS NOT NULL)
        );
        CREATE UNIQUE INDEX ON %1$I.at_membership_plans(lower(name));
        CREATE TABLE %1$I.at_membership_prices (
            plan_id integer NOT NULL REFERENCES %1$I.at_membership_plans(id),
            effective_on date NOT NULL,
            amount_minor bigint NOT NULL CHECK (amount_minor BETWEEN 0 AND 99999999),
            PRIMARY KEY (plan_id,effective_on)
        );
        ALTER TABLE %1$I.at_inventory_reservations RENAME TO at_booking_orders;
        ALTER TABLE %1$I.at_booking_orders
            ALTER COLUMN inventory_id DROP NOT NULL,
            ALTER COLUMN variant_id DROP NOT NULL,
            ALTER COLUMN departure DROP NOT NULL,
            DROP CONSTRAINT at_inventory_reservations_charging_unit_check,
            ADD COLUMN membership_plan_id integer REFERENCES %1$I.at_membership_plans(id),
            ADD CONSTRAINT booking_order_subject CHECK (
                (membership_plan_id IS NULL AND inventory_id IS NOT NULL AND variant_id IS NOT NULL AND
                    departure IS NOT NULL AND charging_unit IN ('day','week','night'))
                OR
                (membership_plan_id IS NOT NULL AND inventory_id IS NULL AND variant_id IS NULL AND
                    allocation_id IS NULL AND trip_id IS NULL AND units=1 AND
                    ((charging_unit='annual' AND departure IS NOT NULL) OR (charging_unit='lifetime' AND departure IS NULL)))
            );
        CREATE TABLE %1$I.at_membership_order_people (
            order_id integer NOT NULL REFERENCES %1$I.at_booking_orders(id),
            person_id integer NOT NULL REFERENCES %2$I.st_users(id),
            PRIMARY KEY (order_id,person_id)
        );
        CREATE INDEX ON %1$I.at_membership_order_people(person_id,order_id);
    $ddl$,namespace,current_schema());
END;
$migration$;

INSERT INTO et_resource(name)
SELECT name FROM (VALUES ('bookingV2Membership'),('bookingV2MembershipAdmin')) AS added(name)
WHERE NOT EXISTS(SELECT 1 FROM et_resource r WHERE lower(r.name)=lower(added.name));

INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT g.id,r.id,m.id,s.id
FROM st_group g CROSS JOIN et_resource r CROSS JOIN et_access_level m CROSS JOIN et_access_scope s
WHERE (
  g.system_key IN ('user','admin','sysadmin') AND lower(r.name)='bookingv2membership'
  AND lower(m.name) IN ('get','post','delete') AND lower(s.name)='own'
) OR (
  g.system_key IN ('admin','sysadmin') AND lower(r.name)='bookingv2membershipadmin'
  AND lower(m.name) IN ('get','post') AND lower(s.name)='any'
)
ON CONFLICT DO NOTHING;
