-- Approval belongs to an account and cycle. Checkout still re-quotes the
-- selected variant and dates under the account lock. Declines remain on file.
CREATE TABLE at_tm2_membership_applications (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id integer NOT NULL REFERENCES st_users(id),
    cycle_id bigint NOT NULL REFERENCES at_tm2_membership_cycles(id),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','declined')),
    requested_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    decided_at timestamptz,
    decided_by integer REFERENCES st_users(id) CHECK (decided_by <> user_id),
    reason text NOT NULL DEFAULT '' CHECK (length(reason)<=500),
    version bigint NOT NULL DEFAULT 1,
    CHECK ((status='pending' AND decided_at IS NULL AND decided_by IS NULL AND version=1 AND reason='')
        OR (status<>'pending' AND decided_at IS NOT NULL AND decided_by IS NOT NULL AND version=2)),
    CHECK (status<>'declined' OR length(btrim(reason))>0)
);
CREATE UNIQUE INDEX membership_one_application ON at_tm2_membership_applications(user_id,cycle_id)
    WHERE status<>'declined';
CREATE INDEX membership_applicant_history ON at_tm2_membership_applications(user_id,id);

-- A separate setting for combined checkout. Never changes current eligibility.
CREATE TABLE at_tm2_membership_pricing (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    same_checkout boolean NOT NULL DEFAULT false,
    version bigint NOT NULL DEFAULT 1 CHECK (version>0),
    modified_by integer REFERENCES st_users(id),
    modified_at timestamptz
);
INSERT INTO at_tm2_membership_pricing DEFAULT VALUES;

DO $migration$
DECLARE
    app text := quote_ident(current_schema());
    routine oid;
    body text;
    updated text;
BEGIN
    -- 0086 moved membership eligibility into is_member_on. Accounts without
    -- a legacy status lookup row must also be able to apply as non-members.
    SELECT oid,prosrc INTO STRICT routine,body FROM pg_proc
        WHERE pronamespace=current_schema()::regnamespace AND proname='membership_offers'
          AND proowner=current_user::regrole AND proconfig=ARRAY['search_path=pg_catalog'];
    updated := replace(body,'JOIN '||app||'.et_member_status AS status ON status.id = account.member_status_id','');
    IF updated=body OR strpos(body,'is_member_on(')=0 THEN
        RAISE EXCEPTION 'Unexpected membership offer function';
    END IF;
    EXECUTE replace(pg_get_functiondef(routine),body,updated);

    EXECUTE replace($ddl$
-- AFTER INSERT avoids interfering with retries that reuse an existing purchase.
-- Settlement, expiry and recovery of earlier purchases do not insert purchases.
CREATE FUNCTION __app__.require_membership_approval()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
BEGIN
    IF NOT EXISTS (SELECT FROM __app__.at_tm2_membership_applications
                   WHERE user_id=NEW.user_id AND cycle_id=NEW.cycle_id AND status='approved') THEN
        RAISE EXCEPTION USING ERRCODE='TM205', MESSAGE='Membership approval required';
    END IF;
    RETURN NEW;
END
$fn$;
REVOKE ALL ON FUNCTION __app__.require_membership_approval() FROM PUBLIC;
CREATE TRIGGER membership_approval AFTER INSERT ON __app__.at_tm2_membership_purchases
    FOR EACH ROW EXECUTE FUNCTION __app__.require_membership_approval();

CREATE FUNCTION __app__.membership_summary(account_id integer, service_day date)
RETURNS TABLE(active boolean,eligible boolean,covered_until date)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fn$
    WITH today AS (SELECT (statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date AS day),
    coverage AS (
        SELECT membership_validity AS dates FROM __app__.st_users WHERE id=account_id
        UNION ALL
        SELECT valid_dates FROM __app__.at_tm2_membership_terms WHERE user_id=account_id AND revoked_at IS NULL
    )
    SELECT __app__.is_member_on(account_id,day),__app__.is_member_on(account_id,coalesce(service_day,day)),
        (SELECT upper(span)-1 FROM unnest((SELECT range_agg(dates) FROM coverage)) span WHERE span @> day)
    FROM today
$fn$;
REVOKE ALL ON FUNCTION __app__.membership_summary(integer,date) FROM PUBLIC;

CREATE FUNCTION __app__.membership_history_for(account_id integer)
RETURNS TABLE(id bigint,cycle_id bigint,variant_id bigint,product_name text,variant_name text,
              starts_on date,ends_on date,amount_minor bigint,currency text,state text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fn$
    SELECT p.id,p.cycle_id,p.variant_id,p.product_name,p.variant_name,lower(p.valid_dates),upper(p.valid_dates),
           p.amount_minor,p.currency,CASE WHEN t.revoked_at IS NOT NULL THEN 'revoked'
             WHEN p.paid_at IS NOT NULL THEN 'confirmed' WHEN m.purchase_id IS NOT NULL THEN 'manual'
             ELSE 'checkout' END
    FROM __app__.at_tm2_membership_purchases p
    LEFT JOIN __app__.at_tm2_membership_terms t ON t.purchase_id=p.id
    LEFT JOIN __app__.at_tm2_manual_membership_payments m ON m.purchase_id=p.id
    WHERE p.user_id=account_id AND p.expired_at IS NULL
$fn$;
REVOKE ALL ON FUNCTION __app__.membership_history_for(integer) FROM PUBLIC;
$ddl$, '__app__',app);

    IF EXISTS (SELECT FROM et_resource WHERE lower(name) IN ('tm2membershipapprovals','tm2membershippolicy')) THEN
        RAISE EXCEPTION 'Resolve conflicting membership resources before migrating';
    END IF;
    INSERT INTO et_resource(name,description) VALUES
        ('tm2MembershipApprovals','Review club membership applications'),
        ('tm2MembershipPolicy','Manage combined checkout membership pricing');
    INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
    SELECT g.id,r.id,m.id,s.id
    FROM st_group g CROSS JOIN et_resource r CROSS JOIN et_access_level m CROSS JOIN et_access_scope s
    WHERE g.system_key IN ('admin','sysadmin') AND lower(s.name)='any'
      AND ((r.name='tm2MembershipApprovals' AND lower(m.name) IN ('get','post'))
        OR (r.name='tm2MembershipPolicy' AND lower(m.name) IN ('get','put')));
    IF (SELECT count(*) FROM st_group_resource g JOIN et_resource r ON r.id=g.resource_id
        WHERE r.name IN ('tm2MembershipApprovals','tm2MembershipPolicy'))<>8 THEN
        RAISE EXCEPTION 'Expected eight membership administration grants';
    END IF;
END
$migration$;
