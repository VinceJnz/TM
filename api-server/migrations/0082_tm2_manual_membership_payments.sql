DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
BEGIN
    EXECUTE replace(replace($ddl$
CREATE TABLE __tm2__.manual_membership_payments (
    purchase_id bigint PRIMARY KEY REFERENCES __tm2__.membership_purchases(id),
    deposit_reference text,
    received_on date,
    recorded_by integer REFERENCES __shared__.st_users(id),
    recorded_at timestamptz,
    CHECK ((deposit_reference IS NULL AND received_on IS NULL AND recorded_by IS NULL AND recorded_at IS NULL)
        OR (length(btrim(deposit_reference)) BETWEEN 1 AND 200 AND received_on IS NOT NULL
            AND recorded_by IS NOT NULL AND recorded_at IS NOT NULL))
);
CREATE UNIQUE INDEX manual_membership_deposit_once
    ON __tm2__.manual_membership_payments (lower(deposit_reference)) WHERE deposit_reference IS NOT NULL;

CREATE FUNCTION __tm2__.start_manual_membership_payment(
    requester integer, requested_cycle bigint, requested_variant bigint, expected_amount bigint,
    expected_start date, expected_end date, requested_at timestamptz
)
RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $start$
DECLARE
    purchase_id bigint;
BEGIN
    IF expected_amount NOT BETWEEN 1 AND 49 THEN
        RETURN NULL;
    END IF;
    PERFORM 1 FROM __shared__.st_users WHERE id=requester FOR UPDATE;
    SELECT purchase.id INTO purchase_id
    FROM __tm2__.membership_purchases AS purchase
    JOIN __tm2__.manual_membership_payments AS manual ON manual.purchase_id=purchase.id
    WHERE purchase.user_id=requester AND purchase.cycle_id=requested_cycle AND purchase.variant_id=requested_variant
      AND purchase.amount_minor=expected_amount AND purchase.valid_dates=daterange(expected_start,expected_end,'[)')
      AND purchase.expired_at IS NULL AND purchase.paid_at IS NULL;
    IF FOUND THEN
        RETURN purchase_id;
    END IF;
    purchase_id := __tm2__.prepare_membership_purchase(
        requester,requested_cycle,requested_variant,expected_amount,expected_start,expected_end,requested_at);
    IF purchase_id IS NULL THEN
        RETURN NULL;
    END IF;
    UPDATE __tm2__.membership_purchases AS purchase SET next_recovery_at='infinity',
        expires_at=upper(purchase.valid_dates)::timestamp AT TIME ZONE 'Pacific/Auckland'
    WHERE purchase.id=purchase_id AND purchase.currency='NZD';
    IF NOT FOUND THEN
        RAISE EXCEPTION USING ERRCODE='TM203', MESSAGE='Invalid currency for manual membership payment';
    END IF;
    INSERT INTO __tm2__.manual_membership_payments AS manual (purchase_id) VALUES (purchase_id);
    RETURN purchase_id;
EXCEPTION WHEN SQLSTATE 'TM203' THEN
    RETURN NULL;
END
$start$;

CREATE FUNCTION __tm2__.manual_membership_payments_for(requester integer)
RETURNS TABLE (
    id bigint,cycle_id bigint,member_name text,product_name text,amount_minor bigint,starts_on date,ends_on date,received_on date
)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $payments$
    SELECT purchase.id,purchase.cycle_id,account.name::text,purchase.product_name,purchase.amount_minor,
        lower(purchase.valid_dates),upper(purchase.valid_dates),manual.received_on
    FROM __tm2__.manual_membership_payments AS manual
    JOIN __tm2__.membership_purchases AS purchase ON purchase.id=manual.purchase_id
    JOIN __shared__.st_users AS account ON account.id=purchase.user_id
    WHERE purchase.expired_at IS NULL AND (requester IS NULL OR purchase.user_id=requester);
$payments$;

CREATE FUNCTION __tm2__.record_manual_membership_payment(
    requested_purchase bigint, actor integer, received_minor bigint, received_date date, bank_reference text
)
RETURNS text LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $record$
DECLARE
    purchase __tm2__.membership_purchases%ROWTYPE;
    manual __tm2__.manual_membership_payments%ROWTYPE;
    account_id integer;
    recorded_when timestamptz := statement_timestamp();
    receipt_time timestamptz;
BEGIN
    SELECT user_id INTO account_id FROM __tm2__.membership_purchases WHERE id=requested_purchase;
    IF NOT FOUND THEN
        RETURN 'missing';
    END IF;
    PERFORM 1 FROM __shared__.st_users WHERE id=account_id FOR UPDATE;
    SELECT * INTO purchase FROM __tm2__.membership_purchases WHERE id=requested_purchase FOR UPDATE;
    SELECT * INTO manual FROM __tm2__.manual_membership_payments WHERE purchase_id=requested_purchase FOR UPDATE;
    IF NOT FOUND OR purchase.expired_at IS NOT NULL THEN
        RETURN 'missing';
    END IF;
    IF purchase.amount_minor IS DISTINCT FROM received_minor
       OR received_date IS NULL OR NOT purchase.valid_dates @> received_date
       OR received_date > (recorded_when AT TIME ZONE 'Pacific/Auckland')::date
       OR COALESCE(length(btrim(bank_reference)),0) NOT BETWEEN 1 AND 200 THEN
        RETURN 'invalid_payment';
    END IF;
    IF manual.recorded_at IS NOT NULL THEN
        RETURN CASE WHEN manual.received_on=received_date AND lower(manual.deposit_reference)=lower(btrim(bank_reference))
            THEN 'confirmed' ELSE 'already_recorded' END;
    END IF;
    receipt_time := greatest(purchase.accepted_at, received_date::timestamp AT TIME ZONE 'Pacific/Auckland');
    IF NOT __tm2__.finalize_verified_membership_checkout(
        requested_purchase,'tm2-manual-'||requested_purchase::text,received_minor,'NZD',receipt_time
    ) THEN
        RETURN 'unavailable';
    END IF;
    UPDATE __tm2__.manual_membership_payments
    SET deposit_reference=btrim(bank_reference),received_on=received_date,recorded_by=actor,recorded_at=recorded_when
    WHERE purchase_id=requested_purchase;
    RETURN 'confirmed';
EXCEPTION WHEN unique_violation THEN
    RETURN 'payment_reference_used';
END
$record$;

REVOKE EXECUTE ON FUNCTION __tm2__.start_manual_membership_payment(integer,bigint,bigint,bigint,date,date,timestamptz) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.manual_membership_payments_for(integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.record_manual_membership_payment(bigint,integer,bigint,date,text) FROM PUBLIC;
$ddl$, '__tm2__', ns), '__shared__', quote_ident(current_schema()));
END
$migration$;

INSERT INTO et_resource (name)
SELECT 'tm2ManualMembershipPayments'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name)='tm2manualmembershippayments');

INSERT INTO st_group_resource (group_id,resource_id,access_level_id,access_scope_id)
SELECT groups.id,resource.id,method.id,scope.id
FROM st_group AS groups CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('admin','sysadmin') AND lower(resource.name)='tm2manualmembershippayments'
  AND lower(method.name) IN ('get','post') AND lower(scope.name)='any'
ON CONFLICT DO NOTHING;
