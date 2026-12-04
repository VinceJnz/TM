DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
BEGIN
    EXECUTE replace($ddl$
CREATE FUNCTION __tm2__.create_catalogue_product(input jsonb)
RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $create$
DECLARE
    new_product bigint;
    new_variant bigint;
    pool_ids bigint[] := ARRAY[]::bigint[];
    pool_id bigint;
    item jsonb;
BEGIN
    IF COALESCE(jsonb_array_length(input->'variants'), 0) = 0 THEN
        RAISE EXCEPTION 'A product requires at least one variant' USING ERRCODE = '23514';
    END IF;
    INSERT INTO __tm2__.products (name, description, visibility, data, state)
    VALUES (input->>'name', input->>'description', input->>'visibility', input->'data', 'published')
    RETURNING id INTO new_product;

    INSERT INTO __tm2__.product_groups (product_id, group_id)
    SELECT new_product, value::integer
    FROM jsonb_array_elements_text(COALESCE(NULLIF(input->'group_ids', 'null'), '[]'));

    FOR item IN SELECT value FROM jsonb_array_elements(COALESCE(NULLIF(input->'stock_pools', 'null'), '[]')) LOOP
        INSERT INTO __tm2__.stock_pools (product_id, name, stock_unit, quantity)
        VALUES (new_product, item->>'name', item->>'stock_unit', (item->>'quantity')::integer)
        RETURNING id INTO pool_id;
        pool_ids := array_append(pool_ids, pool_id);
    END LOOP;

    FOR item IN SELECT value FROM jsonb_array_elements(input->'variants') LOOP
        pool_id := pool_ids[(item->>'pool_number')::integer];
        IF item->>'charge_unit' IN ('night', 'day', 'once') AND NOT EXISTS (
            SELECT 1 FROM __tm2__.stock_pools AS pool WHERE pool.id = pool_id
              AND pool.stock_unit = CASE item->>'charge_unit'
                  WHEN 'night' THEN 'bed_night' WHEN 'day' THEN 'item_day' ELSE 'item' END
        ) THEN
            RAISE EXCEPTION 'Variant stock unit does not match the charging unit' USING ERRCODE = '23514';
        END IF;
        INSERT INTO __tm2__.variants (product_id, stock_pool_id, name, description,
            data, price_minor, currency, charge_unit, stock_code)
        VALUES (new_product, pool_id, item->>'name', item->>'description',
            item->'data', (item->>'price_minor')::bigint, item->>'currency', item->>'charge_unit', item->>'stock_code')
        RETURNING id INTO new_variant;

        INSERT INTO __tm2__.variant_rates (product_id, variant_id, age_group_id, is_member)
        SELECT new_product, new_variant, rate.age_group_id, rate.is_member
        FROM jsonb_to_recordset(COALESCE(NULLIF(item->'rates', 'null'), '[]')) AS rate(age_group_id integer, is_member boolean);
    END LOOP;
    RETURN new_product;
END
$create$;

-- Page product IDs before aggregating inventory and rates.
CREATE FUNCTION __tm2__.list_catalogue_products(page_after bigint, page_offset integer, page_limit integer)
RETURNS TABLE (
    id bigint, name text, description text, visibility text, state text,
    data jsonb, group_ids jsonb, stock_pools jsonb, variants jsonb
)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $list$
    SELECT product.id, product.name, product.description, product.visibility, product.state, product.data,
        COALESCE((SELECT jsonb_agg(allowed.group_id ORDER BY allowed.group_id)
            FROM __tm2__.product_groups AS allowed WHERE allowed.product_id = product.id), '[]'),
        COALESCE((SELECT jsonb_agg(jsonb_build_object('id', pool.id, 'name', pool.name,
            'stock_unit', pool.stock_unit, 'quantity', pool.quantity) ORDER BY pool.id)
            FROM __tm2__.stock_pools AS pool WHERE pool.product_id = product.id), '[]'),
        COALESCE((SELECT jsonb_agg(jsonb_build_object('id', variant.id, 'stock_pool_id', variant.stock_pool_id,
            'name', variant.name, 'description', variant.description, 'data', variant.data,
            'price_minor', variant.price_minor, 'currency', variant.currency, 'charge_unit', variant.charge_unit,
            'stock_code', variant.stock_code, 'retired', variant.retired_at IS NOT NULL,
            'rates', COALESCE((SELECT jsonb_agg(jsonb_build_object('age_group_id', rate.age_group_id,
                'is_member', rate.is_member) ORDER BY rate.age_group_id, rate.is_member)
                FROM __tm2__.variant_rates AS rate WHERE rate.variant_id = variant.id), '[]')) ORDER BY variant.id)
            FROM __tm2__.variants AS variant WHERE variant.product_id = product.id), '[]')
    FROM (
        SELECT id, name, description, visibility, state, data
        FROM __tm2__.products WHERE id > page_after
        ORDER BY id OFFSET page_offset LIMIT page_limit
    ) AS product
    ORDER BY product.id;
$list$;

REVOKE EXECUTE ON FUNCTION __tm2__.create_catalogue_product(jsonb) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.list_catalogue_products(bigint,integer,integer) FROM PUBLIC;
$ddl$, '__tm2__', ns);
END
$migration$;

INSERT INTO et_resource (name)
SELECT 'tm2Catalogue'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name) = 'tm2catalogue');

INSERT INTO st_group_resource (group_id, resource_id, access_level_id, access_scope_id)
SELECT groups.id, resource.id, method.id, scope.id
FROM st_group AS groups
CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method
CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('admin', 'sysadmin')
  AND lower(resource.name) = 'tm2catalogue'
  AND lower(method.name) IN ('get', 'post')
  AND lower(scope.name) = 'any'
ON CONFLICT DO NOTHING;
