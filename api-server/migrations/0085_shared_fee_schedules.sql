-- Keep the original rate and group IDs, sequences, versions and references.
-- Compare participant quotes inside the cutover transaction, under write locks.
LOCK TABLE at_trip_cost_groups, at_trip_costs, at_trips, at_bookings,
    at_booking_people, st_users, at_tm2_products, at_tm2_variants,
    at_tm2_stock_pools, at_tm2_variant_rates IN SHARE ROW EXCLUSIVE MODE;

CREATE TEMP TABLE phase2_quotes ON COMMIT DROP AS
SELECT b.id, b.booking_price, count(p.id) AS people, count(c.id) AS matches,
       sum(c.amount) * (extract(epoch FROM b.to_date-b.from_date)/86400) AS base
FROM at_bookings b JOIN at_trips t ON t.id=b.trip_id
LEFT JOIN at_booking_people p ON p.booking_id=b.id
LEFT JOIN st_users u ON u.id=p.person_id
LEFT JOIN at_trip_costs c ON c.trip_cost_group_id=t.trip_cost_group_id
    AND c.member_status_id=u.member_status_id AND c.user_age_group_id=u.user_age_group_id
GROUP BY b.id;
CREATE TEMP TABLE phase2_prices ON COMMIT DROP AS
SELECT id,product_id,stock_pool_id,price_minor,currency,charge_unit,stock_code FROM at_tm2_variants;

CREATE TYPE fee_kind AS ENUM ('trip','membership','hire','accommodation');
CREATE TYPE fee_choice AS ENUM ('lookup','not_applicable');
ALTER TABLE at_trip_cost_groups RENAME TO at_cost_groups;
ALTER TABLE at_trip_costs RENAME TO at_fee_rates;
ALTER TABLE at_cost_groups RENAME COLUMN created TO created_at;
ALTER TABLE at_cost_groups RENAME COLUMN modified TO modified_at;
ALTER TABLE at_fee_rates RENAME COLUMN created TO created_at;
ALTER TABLE at_fee_rates RENAME COLUMN modified TO modified_at;
ALTER TABLE at_fee_rates RENAME COLUMN trip_cost_group_id TO cost_group_id;
ALTER TABLE at_fee_rates RENAME COLUMN user_age_group_id TO age_group_id;

-- Both historical trigger names exist in the field. Replace just the two
-- timestamp triggers, leaving optimistic edit-version triggers in place.
CREATE FUNCTION touch_fee_modified_at() RETURNS trigger LANGUAGE plpgsql
SET search_path=pg_catalog AS $fn$
BEGIN
    NEW.modified_at:=CURRENT_TIMESTAMP;
    RETURN NEW;
END
$fn$;
REVOKE ALL ON FUNCTION touch_fee_modified_at() FROM PUBLIC;
DO $triggers$
DECLARE item record;
BEGIN
    FOR item IN SELECT tgrelid::regclass AS relation,tgname FROM pg_trigger
        WHERE tgrelid IN ('at_cost_groups'::regclass,'at_fee_rates'::regclass)
        AND NOT tgisinternal AND tgfoid='update_modified_column()'::regprocedure
    LOOP
        EXECUTE format('DROP TRIGGER %I ON %s',item.tgname,item.relation);
    END LOOP;
END
$triggers$;
CREATE TRIGGER touch_modified_at BEFORE UPDATE ON at_cost_groups
    FOR EACH ROW EXECUTE FUNCTION touch_fee_modified_at();
CREATE TRIGGER touch_modified_at BEFORE UPDATE ON at_fee_rates
    FOR EACH ROW EXECUTE FUNCTION touch_fee_modified_at();

-- Older adopted databases use SERIAL defaults without an ownership link.
-- Preserve any high-water mark above the highest retained ID.
DO $sequences$
DECLARE
    item record;
    seq regclass;
    next_id bigint;
BEGIN
    FOR item IN SELECT * FROM (VALUES
        ('at_trip_cost_groups_id_seq','at_cost_groups'),
        ('at_trip_costs_id_seq','at_fee_rates')
    ) AS names(old_name,table_name) LOOP
        seq := format('%I.%I',current_schema(),item.old_name)::regclass;
        IF pg_get_serial_sequence(item.table_name,'id') IS NULL THEN
            EXECUTE format('ALTER SEQUENCE %s OWNED BY %I.id',seq,item.table_name);
        END IF;
        EXECUTE format('SELECT greatest(coalesce((SELECT max(id) FROM %I),0)+1,
            last_value+is_called::integer) FROM %s',item.table_name,seq) INTO next_id;
        EXECUTE format('ALTER SEQUENCE %s RESTART WITH %s',seq,next_id);
        EXECUTE format('ALTER SEQUENCE %s RENAME TO %I',seq,item.table_name||'_id_seq');
    END LOOP;
END
$sequences$;

ALTER TABLE at_cost_groups
    ALTER COLUMN description TYPE text,
    ADD COLUMN fee_type fee_kind NOT NULL DEFAULT 'trip',
    ADD CONSTRAINT at_cost_groups_id_type_key UNIQUE(id,fee_type);
ALTER TABLE at_fee_rates
    ALTER COLUMN member_status_id DROP NOT NULL,
    ALTER COLUMN age_group_id DROP NOT NULL,
    ALTER COLUMN season_id DROP NOT NULL,
    ALTER COLUMN amount TYPE numeric(19,2),
    ADD COLUMN fee_type fee_kind NOT NULL DEFAULT 'trip',
    ADD COLUMN currency text NOT NULL DEFAULT 'NZD',
    ADD COLUMN charge_unit text NOT NULL DEFAULT 'day',
    ADD COLUMN rate_key text,
    ADD COLUMN member_choice fee_choice NOT NULL DEFAULT 'lookup',
    ADD COLUMN age_choice fee_choice NOT NULL DEFAULT 'lookup',
    ADD COLUMN season_choice fee_choice NOT NULL DEFAULT 'lookup',
    ADD CONSTRAINT at_fee_rates_group_type_fkey FOREIGN KEY (cost_group_id,fee_type)
        REFERENCES at_cost_groups(id,fee_type),
    ADD CONSTRAINT at_fee_rates_currency_check CHECK (currency ~ '^[A-Z]{3}$'),
    ADD CONSTRAINT at_fee_rates_amount_bounds CHECK (amount BETWEEN 0 AND 92233720368547758.07),
    ADD CONSTRAINT at_fee_rates_choices_check CHECK (
        (member_choice='lookup')=(member_status_id IS NOT NULL) AND
        (age_choice='lookup')=(age_group_id IS NOT NULL) AND
        (season_choice='lookup')=(season_id IS NOT NULL) AND
        CASE WHEN fee_type='trip' THEN
            member_choice='lookup' AND age_choice='lookup' AND season_choice='lookup'
            AND charge_unit='day' AND currency='NZD' AND rate_key IS NULL AND amount<=99999999.99
        ELSE
            member_choice='not_applicable' AND age_choice='not_applicable'
            AND season_choice='not_applicable' AND rate_key IS NOT NULL AND btrim(rate_key)<>''
            AND ((fee_type='membership' AND charge_unit='membership_term')
              OR (fee_type='hire' AND charge_unit IN ('day','once'))
              OR (fee_type='accommodation' AND charge_unit='night'))
        END),
    ADD CONSTRAINT at_fee_rates_catalogue_key UNIQUE (cost_group_id,rate_key),
    ADD CONSTRAINT at_fee_rates_assignment_key UNIQUE (id,cost_group_id,charge_unit);
ALTER TABLE at_fee_rates ADD COLUMN amount_minor bigint GENERATED ALWAYS AS ((amount * 100)::bigint) STORED;

-- Install missing keys on adopted databases, without duplicating fresh-install keys.
DO $keys$
DECLARE
    item record;
    col smallint;
BEGIN
    FOR item IN SELECT * FROM (VALUES
        ('member_status_id','et_member_status'), ('age_group_id','et_user_age_groups'), ('season_id','et_seasons')
    ) AS fields(field_name,ref_table) LOOP
        SELECT attnum INTO col FROM pg_attribute WHERE attrelid='at_fee_rates'::regclass AND attname=item.field_name;
        IF NOT EXISTS (SELECT FROM pg_constraint WHERE conrelid='at_fee_rates'::regclass
            AND contype='f' AND conkey=ARRAY[col] AND confrelid=item.ref_table::regclass) THEN
            EXECUTE format('ALTER TABLE at_fee_rates ADD FOREIGN KEY (%I) REFERENCES %I(id) ON DELETE RESTRICT',
                item.field_name,item.ref_table);
        END IF;
    END LOOP;
    IF NOT EXISTS (SELECT FROM pg_constraint WHERE conrelid='at_fee_rates'::regclass
        AND contype='u' AND pg_get_constraintdef(oid)='UNIQUE (cost_group_id, member_status_id, age_group_id, season_id)') THEN
        ALTER TABLE at_fee_rates ADD CONSTRAINT at_fee_rates_trip_key
            UNIQUE(cost_group_id,member_status_id,age_group_id,season_id);
    END IF;
END
$keys$;
ALTER TABLE at_trips ADD COLUMN fee_type fee_kind GENERATED ALWAYS AS ('trip'::fee_kind) STORED;
ALTER TABLE at_trips ADD CONSTRAINT at_trips_cost_group_type_fkey
    FOREIGN KEY(trip_cost_group_id,fee_type) REFERENCES at_cost_groups(id,fee_type);

-- Legacy commands retain their field names and only see trip schedules.
CREATE VIEW at_trip_cost_groups WITH (security_barrier=true) AS
SELECT id,description,created_at AS created,modified_at AS modified,version
FROM at_cost_groups WHERE fee_type='trip' WITH CASCADED CHECK OPTION;
CREATE VIEW at_trip_costs WITH (security_barrier=true) AS
SELECT id,cost_group_id AS trip_cost_group_id,description,member_status_id,
    age_group_id AS user_age_group_id,season_id,amount,created_at AS created,modified_at AS modified,version
FROM at_fee_rates WHERE fee_type='trip' WITH CASCADED CHECK OPTION;

-- A product can have one schedule of each type. Multiple products may share
-- the same schedule. Participant eligibility remains separate from unit prices.
CREATE TABLE at_tm2_product_cost_groups (
    product_id bigint NOT NULL REFERENCES at_tm2_products(id),
    fee_type fee_kind NOT NULL CHECK (fee_type <> 'trip'),
    cost_group_id integer NOT NULL,
    PRIMARY KEY(product_id,fee_type),
    UNIQUE(product_id,cost_group_id),
    FOREIGN KEY(cost_group_id,fee_type) REFERENCES at_cost_groups(id,fee_type)
);
ALTER TABLE at_tm2_variants RENAME TO at_tm2_product_variants;
ALTER TABLE at_tm2_variant_rates RENAME TO at_tm2_variant_eligibility;
CREATE VIEW at_tm2_variant_rates AS
SELECT product_id,variant_id,age_group_id,is_member FROM at_tm2_variant_eligibility;
ALTER TABLE at_tm2_stock_pools ADD CONSTRAINT at_tm2_stock_pools_product_unit_key UNIQUE(product_id,id,stock_unit);
ALTER TABLE at_tm2_product_variants
    ADD COLUMN fee_rate_id integer,
    ADD COLUMN cost_group_id integer,
    ADD COLUMN stock_unit text GENERATED ALWAYS AS (
        CASE charge_unit WHEN 'day' THEN 'item_day' WHEN 'night' THEN 'bed_night'
                         WHEN 'once' THEN 'item' ELSE NULL END) STORED,
    ADD CONSTRAINT at_tm2_product_variants_pool_unit_fkey
        FOREIGN KEY(product_id,stock_pool_id,stock_unit) REFERENCES at_tm2_stock_pools(product_id,id,stock_unit);

DO $migration$
BEGIN
EXECUTE replace($ddl$
CREATE FUNCTION __app__.assign_catalogue_rate(product bigint, unit text, code text, price bigint, iso text)
RETURNS TABLE(group_id integer,rate_id integer) LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
DECLARE
    kind __app__.fee_kind;
    product_name text;
BEGIN
    kind := CASE unit WHEN 'membership_term' THEN 'membership' WHEN 'night' THEN 'accommodation'
            WHEN 'day' THEN 'hire' WHEN 'once' THEN 'hire' END;
    SELECT name INTO STRICT product_name FROM __app__.at_tm2_products WHERE id=product FOR UPDATE;
    SELECT cost_group_id INTO group_id FROM __app__.at_tm2_product_cost_groups
        WHERE product_id=product AND fee_type=kind;
    IF NOT FOUND THEN
        INSERT INTO __app__.at_cost_groups(description,fee_type) VALUES (product_name,kind) RETURNING id INTO group_id;
        INSERT INTO __app__.at_tm2_product_cost_groups(product_id,fee_type,cost_group_id) VALUES (product,kind,group_id);
    END IF;
    INSERT INTO __app__.at_fee_rates(cost_group_id,fee_type,charge_unit,rate_key,amount,currency,
        member_choice,age_choice,season_choice)
    VALUES (group_id,kind,unit,code,price::numeric * 0.01,iso,'not_applicable','not_applicable','not_applicable')
    RETURNING id INTO rate_id;
    RETURN NEXT;
END
$fn$;
REVOKE ALL ON FUNCTION __app__.assign_catalogue_rate(bigint,text,text,bigint,text) FROM PUBLIC;
$ddl$, '__app__',quote_ident(current_schema()));
END
$migration$;

DO $backfill$
DECLARE v record;
BEGIN
    FOR v IN SELECT * FROM phase2_prices ORDER BY product_id,id LOOP
        UPDATE at_tm2_product_variants SET (cost_group_id,fee_rate_id) =
            (SELECT group_id,rate_id FROM assign_catalogue_rate(v.product_id,v.charge_unit,v.stock_code,v.price_minor,v.currency))
        WHERE id=v.id;
    END LOOP;
END
$backfill$;
ALTER TABLE at_tm2_product_variants
    ALTER COLUMN fee_rate_id SET NOT NULL,
    ALTER COLUMN cost_group_id SET NOT NULL,
    ADD CONSTRAINT at_tm2_product_variants_group_fkey FOREIGN KEY(product_id,cost_group_id)
        REFERENCES at_tm2_product_cost_groups(product_id,cost_group_id),
    ADD CONSTRAINT at_tm2_product_variants_fee_rate_fkey FOREIGN KEY(fee_rate_id,cost_group_id,charge_unit)
        REFERENCES at_fee_rates(id,cost_group_id,charge_unit);

DO $verify$
BEGIN
    IF EXISTS (SELECT FROM phase2_prices old LEFT JOIN at_tm2_product_variants v ON v.id=old.id
        LEFT JOIN at_fee_rates r ON r.id=v.fee_rate_id
        WHERE (old.price_minor,old.currency,old.charge_unit) IS DISTINCT FROM (r.amount_minor,r.currency,r.charge_unit))
    THEN RAISE EXCEPTION 'Catalogue fee conversion mismatch'; END IF;
    IF EXISTS (
        SELECT * FROM phase2_quotes
        EXCEPT ALL
        SELECT b.id,b.booking_price,count(p.id),count(c.id),sum(c.amount)*(extract(epoch FROM b.to_date-b.from_date)/86400)
        FROM at_bookings b JOIN at_trips t ON t.id=b.trip_id
        LEFT JOIN at_booking_people p ON p.booking_id=b.id LEFT JOIN st_users u ON u.id=p.person_id
        LEFT JOIN at_trip_costs c ON c.trip_cost_group_id=t.trip_cost_group_id
            AND c.member_status_id=u.member_status_id AND c.user_age_group_id=u.user_age_group_id
        GROUP BY b.id
    ) THEN RAISE EXCEPTION 'Trip quote conversion mismatch'; END IF;
END
$verify$;

-- Only remove the duplicated price columns after checking every converted rate.
ALTER TABLE at_tm2_product_variants DROP COLUMN price_minor, DROP COLUMN currency;
CREATE VIEW at_tm2_variants AS
SELECT v.id,v.product_id,v.stock_pool_id,v.name,v.description,v.data,
    r.amount_minor AS price_minor,r.currency,v.charge_unit,v.stock_code,v.retired_at
FROM at_tm2_product_variants v JOIN at_fee_rates r ON r.id=v.fee_rate_id;
DO $migration$
BEGIN
EXECUTE replace($ddl$
CREATE FUNCTION __app__.insert_catalogue_variant() RETURNS trigger LANGUAGE plpgsql
SET search_path=pg_catalog AS $fn$
DECLARE assignment record;
BEGIN
    SELECT * INTO STRICT assignment FROM __app__.assign_catalogue_rate(
        NEW.product_id,NEW.charge_unit,NEW.stock_code,NEW.price_minor,NEW.currency);
    INSERT INTO __app__.at_tm2_product_variants(product_id,stock_pool_id,name,description,data,
        charge_unit,stock_code,retired_at,cost_group_id,fee_rate_id)
    VALUES (NEW.product_id,NEW.stock_pool_id,NEW.name,COALESCE(NEW.description,''),COALESCE(NEW.data,'{}'),
        NEW.charge_unit,NEW.stock_code,NEW.retired_at,assignment.group_id,assignment.rate_id)
    RETURNING id INTO NEW.id;
    RETURN NEW;
END
$fn$;
REVOKE ALL ON FUNCTION __app__.insert_catalogue_variant() FROM PUBLIC;
CREATE TRIGGER insert_catalogue_variant INSTEAD OF INSERT ON __app__.at_tm2_variants
    FOR EACH ROW EXECUTE FUNCTION __app__.insert_catalogue_variant();
$ddl$, '__app__',quote_ident(current_schema()));
END
$migration$;
