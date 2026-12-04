DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
    shared text := quote_ident(current_schema());
BEGIN
    EXECUTE replace(replace($ddl$
CREATE FUNCTION __tm2__.event_admin_choices()
RETURNS TABLE (leaders jsonb, committees jsonb, questionnaires jsonb, products jsonb)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $choices$
    SELECT COALESCE((
        SELECT jsonb_agg(jsonb_build_object('id', account.id, 'name', account.name) ORDER BY lower(account.name), account.id)
        FROM __shared__.st_users AS account
        JOIN __shared__.et_member_status AS membership ON membership.id = account.member_status_id
        JOIN __shared__.et_user_account_status AS status ON status.id = account.user_account_status_id
        WHERE lower(membership.status) = 'member' AND lower(status.status) = 'active'
    ), '[]'), COALESCE((
        SELECT jsonb_agg(jsonb_build_object('id', id, 'name', name) ORDER BY lower(name), id)
        FROM __shared__.st_group
    ), '[]'), COALESCE((
        SELECT jsonb_agg(jsonb_build_object('id', revision.id, 'name', library.name || ' · version ' || revision.revision)
            ORDER BY lower(library.name), revision.revision DESC, revision.id)
        FROM __tm2__.questionnaires AS library
        JOIN __tm2__.questionnaire_revisions AS revision ON revision.questionnaire_id = library.id
        WHERE library.retired_at IS NULL
    ), '[]'), COALESCE((
        SELECT jsonb_agg(jsonb_build_object('id', product.id, 'name', product.name, 'variants', product.variants)
            ORDER BY lower(product.name), product.id)
        FROM (
            SELECT p.id, p.name,
                jsonb_agg(jsonb_build_object('id', variant.id, 'name', variant.name) ORDER BY lower(variant.name), variant.id) AS variants
            FROM __tm2__.products AS p
            JOIN __tm2__.variants AS variant ON variant.product_id = p.id
            WHERE p.state = 'published' AND variant.retired_at IS NULL AND variant.charge_unit IN ('day', 'night')
            GROUP BY p.id, p.name
        ) AS product
    ), '[]');
$choices$;

CREATE FUNCTION __tm2__.event_product_summaries(requested_event bigint)
RETURNS TABLE (id bigint, name text, required_per_participant boolean, reserved_dates bigint)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $products$
    SELECT product.id, product.name, assignment.required_per_participant, count(dates.use_date)
    FROM __tm2__.event_products AS assignment
    JOIN __tm2__.products AS product ON product.id = assignment.product_id
    LEFT JOIN __tm2__.event_reserved_dates AS dates
        ON dates.event_id = assignment.event_id AND dates.product_id = assignment.product_id
    WHERE assignment.event_id = requested_event
    GROUP BY product.id, product.name, assignment.required_per_participant
    ORDER BY lower(product.name), product.id;
$products$;

REVOKE EXECUTE ON FUNCTION __tm2__.event_admin_choices() FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.event_product_summaries(bigint) FROM PUBLIC;
$ddl$, '__tm2__', ns), '__shared__', shared);
END
$migration$;
