-- Normalize names inherited from the former namespaces. Keep application
-- error codes, externally referenced legacy constraints and archived data.
DO $names$
DECLARE
    item record;
    candidate text;
    source_name text;
    suffix text;
BEGIN
    FOR item IN
        WITH targets AS (
            SELECT oid,relname FROM pg_class WHERE relnamespace=current_schema()::regnamespace
                AND relkind='r' AND (left(relname,7)='at_tm2_' OR left(relname,6)='trial_'
                    OR relname IN ('at_cost_groups','at_fee_rates'))
        )
        SELECT t.relname AS parent, c.conname AS old_name, 'constraint' AS kind
          FROM targets t JOIN pg_constraint c ON c.conrelid=t.oid
        UNION ALL
        SELECT t.relname,i.relname,'index'
          FROM targets t JOIN pg_index x ON x.indrelid=t.oid JOIN pg_class i ON i.oid=x.indexrelid
          WHERE NOT EXISTS (SELECT FROM pg_constraint c WHERE c.conindid=i.oid AND c.conrelid=t.oid)
        UNION ALL
        SELECT t.relname,s.relname,'sequence'
          FROM targets t JOIN pg_depend d ON d.refobjid=t.oid
            AND d.refclassid='pg_class'::regclass AND d.classid='pg_class'::regclass AND d.deptype IN ('a','i')
          JOIN pg_class s ON s.oid=d.objid AND s.relkind='S' AND s.relnamespace=current_schema()::regnamespace
    LOOP
        IF starts_with(item.old_name,item.parent||'_') THEN CONTINUE; END IF;
        source_name := CASE item.parent
            WHEN 'at_cost_groups' THEN 'at_trip_cost_groups'
            WHEN 'at_fee_rates' THEN 'at_trip_costs'
            WHEN 'at_tm2_product_variants' THEN 'variants'
            WHEN 'at_tm2_variant_eligibility' THEN 'variant_rates'
            ELSE regexp_replace(item.parent,'^(at_tm2_|trial_)','') END;
        suffix := CASE WHEN starts_with(item.old_name,source_name||'_')
                       THEN substr(item.old_name,length(source_name)+2) ELSE item.old_name END;
        IF item.parent='at_fee_rates' THEN
            suffix := replace(replace(suffix,'trip_cost_group_id','cost_group_id'),'user_age_group_id','age_group_id');
        END IF;
        candidate := item.parent||'_'||suffix;
        IF octet_length(candidate)>63 THEN
            candidate := left(candidate,50)||'_'||left(md5(candidate),12);
        END IF;
        IF item.kind='constraint' THEN
            EXECUTE format('ALTER TABLE %I RENAME CONSTRAINT %I TO %I',item.parent,item.old_name,candidate);
        ELSIF item.kind='index' THEN
            EXECUTE format('ALTER INDEX %I RENAME TO %I',item.old_name,candidate);
        ELSE
            EXECUTE format('ALTER SEQUENCE %I RENAME TO %I',item.old_name,candidate);
        END IF;
    END LOOP;
END
$names$;
