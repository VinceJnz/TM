-- Give each isolated application schema its own TM2 namespace.
DO $migration$
DECLARE
    tm2_namespace text := CASE current_schema()
        WHEN 'public' THEN 'tm2'
        ELSE 'tm2_' || md5(current_schema())
    END;
BEGIN
    EXECUTE replace($ddl$
-- Ages are whole years. PostgreSQL stores int4range in [lower, upper) form.
ALTER TABLE et_user_age_groups
    ADD COLUMN age int4range,
    ADD CONSTRAINT et_user_age_groups_age_valid
        CHECK (age IS NULL OR (NOT isempty(age) AND NOT lower_inf(age) AND lower(age) >= 0)),
    ADD CONSTRAINT et_user_age_groups_age_no_overlap
        EXCLUDE USING gist (age WITH &&);

UPDATE et_user_age_groups AS age_group
SET age = tm2_range.ages
FROM __tm2_schema__.age_ranges AS tm2_range
WHERE age_group.id = tm2_range.age_group_id;

ALTER TABLE __tm2_schema__.variant_rates
    DROP CONSTRAINT variant_rates_age_group_id_fkey,
    ADD CONSTRAINT variant_rates_age_group_id_fkey
        FOREIGN KEY (age_group_id) REFERENCES et_user_age_groups(id);

ALTER TABLE __tm2_schema__.participants
    DROP CONSTRAINT participants_age_group_id_fkey,
    ADD CONSTRAINT participants_age_group_id_fkey
        FOREIGN KEY (age_group_id) REFERENCES et_user_age_groups(id);

DROP TABLE __tm2_schema__.age_ranges;
$ddl$, '__tm2_schema__', quote_ident(tm2_namespace));
END
$migration$;
