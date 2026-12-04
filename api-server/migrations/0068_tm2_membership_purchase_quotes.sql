DO $migration$
DECLARE
    tm2_namespace text := CASE current_schema()
        WHEN 'public' THEN 'tm2'
        ELSE 'tm2_' || md5(current_schema())
    END;
    shared_namespace text := current_schema();
BEGIN
    EXECUTE replace(replace($ddl$
-- Resolve published offers against purchasing account data before displaying prices.
CREATE FUNCTION __tm2__.membership_offers(account_id integer, quoted_on date)
RETURNS TABLE (
    cycle_id bigint, variant_id bigint, product_name text, variant_name text,
    starts_on date, ends_on date, full_price_minor bigint, amount_minor bigint, currency text
)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $offers$
    SELECT cycle.id, variant.id, product.name, variant.name, quote.starts_on,
           quote.ends_on, quote.full_price_minor, quote.amount_minor, quote.currency
    FROM __shared__.st_users AS account
    JOIN __shared__.et_member_status AS status ON status.id = account.member_status_id
    CROSS JOIN __tm2__.membership_cycles AS cycle
    JOIN __shared__.et_user_age_groups AS age_group ON age_group.age @>
        extract(year FROM age(GREATEST(cycle.starts_on, quoted_on), account.user_birth_date))::integer
    JOIN __tm2__.variant_rates AS rate ON rate.age_group_id = age_group.id
        AND rate.is_member = (lower(status.status) = 'member'
                              AND COALESCE(account.membership_validity @> quoted_on, false))
    JOIN __tm2__.variants AS variant ON variant.id = rate.variant_id
    JOIN __tm2__.products AS product ON product.id = variant.product_id
    CROSS JOIN LATERAL __tm2__.quote_membership(variant.id, cycle.id, quoted_on) AS quote
    WHERE account.id = account_id
      AND account.user_birth_date <= quoted_on
      AND (
          product.visibility = 'authenticated'
          OR EXISTS (
              SELECT 1 FROM __tm2__.product_groups AS visible
              JOIN __shared__.st_user_group AS membership ON membership.group_id = visible.group_id
              WHERE visible.product_id = product.id AND membership.user_id = account.id
          )
      )
      AND NOT COALESCE(account.membership_validity && daterange(quote.starts_on, quote.ends_on, '[)'), false)
      AND NOT EXISTS (
          SELECT 1 FROM __tm2__.membership_terms AS paid_term
          WHERE paid_term.user_id = account.id AND paid_term.revoked_at IS NULL
            AND paid_term.valid_dates && daterange(quote.starts_on, quote.ends_on, '[)')
      );
$offers$;

REVOKE EXECUTE ON FUNCTION __tm2__.membership_offers(integer, date) FROM PUBLIC;
$ddl$, '__tm2__', quote_ident(tm2_namespace)), '__shared__', quote_ident(shared_namespace));
END
$migration$;

INSERT INTO et_resource (name)
SELECT 'tm2MembershipOffers'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name) = 'tm2membershipoffers');

INSERT INTO st_group_resource (group_id, resource_id, access_level_id, access_scope_id)
SELECT groups.id, resource.id, method.id, scope.id
FROM st_group AS groups
CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method
CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('user', 'admin', 'sysadmin')
  AND lower(resource.name) = 'tm2membershipoffers'
  AND lower(method.name) = 'get'
  AND lower(scope.name) = 'own'
ON CONFLICT DO NOTHING;
