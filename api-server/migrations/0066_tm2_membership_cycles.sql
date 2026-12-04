DO $migration$
DECLARE
    tm2_namespace text := CASE current_schema()
        WHEN 'public' THEN 'tm2'
        ELSE 'tm2_' || md5(current_schema())
    END;
BEGIN
    EXECUTE replace($ddl$
CREATE TABLE __tm2_schema__.membership_cycles (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    starts_on date NOT NULL CHECK (isfinite(starts_on)),
    ends_on date NOT NULL CHECK (isfinite(ends_on) AND ends_on > starts_on),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    EXCLUDE USING gist (daterange(starts_on, ends_on, '[)') WITH &&)
);

-- The caller supplies a date in the club's local calendar. Advance renewals
-- are limited to the cycle immediately following the current one.
CREATE FUNCTION __tm2_schema__.quote_membership(
    variant_id bigint, cycle_id bigint, quoted_on date
)
RETURNS TABLE (
    starts_on date, ends_on date, full_price_minor bigint, amount_minor bigint, currency text
)
LANGUAGE sql STABLE
SET search_path = pg_catalog
AS $quote$
    SELECT GREATEST(cycle.starts_on, quoted_on), cycle.ends_on, variant.price_minor,
           round(variant.price_minor::numeric
               * (cycle.ends_on - GREATEST(cycle.starts_on, quoted_on))
               / (cycle.ends_on - cycle.starts_on))::bigint,
           variant.currency
    FROM __tm2_schema__.membership_cycles AS cycle
    JOIN __tm2_schema__.variants AS variant ON variant.id = variant_id
    JOIN __tm2_schema__.products AS product ON product.id = variant.product_id
    WHERE cycle.id = cycle_id
      AND variant.charge_unit = 'membership_term'
      AND variant.retired_at IS NULL
      AND product.state = 'published'
      AND (
          quoted_on >= cycle.starts_on AND quoted_on < cycle.ends_on
          OR EXISTS (
              SELECT 1 FROM __tm2_schema__.membership_cycles AS current_cycle
              WHERE current_cycle.ends_on = cycle.starts_on
                AND quoted_on >= current_cycle.starts_on
                AND quoted_on < current_cycle.ends_on
          )
      );
$quote$;

REVOKE EXECUTE ON FUNCTION __tm2_schema__.quote_membership(bigint, bigint, date) FROM PUBLIC;
$ddl$, '__tm2_schema__', quote_ident(tm2_namespace));
END
$migration$;
