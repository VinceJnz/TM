-- Only the protected SysAdmin group receives the two read capabilities.
-- Existing diagnostic grants are preserved. Never adopt an unrelated resource.
DO $audit$
DECLARE
    sys_group integer;
    read_level integer;
    global_scope integer;
    diagnostic integer;
    audit integer;
BEGIN
    SELECT id INTO STRICT sys_group FROM st_group WHERE system_key='sysadmin';
    SELECT id INTO STRICT read_level FROM et_access_level WHERE lower(name)='get';
    SELECT id INTO STRICT global_scope FROM et_access_scope WHERE lower(name)='any';
    SELECT id INTO STRICT diagnostic FROM et_resource WHERE lower(name)='operations';
    IF EXISTS (SELECT FROM et_resource WHERE lower(name)='securityaudit') THEN
        RAISE EXCEPTION 'Resolve existing securityAudit resource before migrating';
    END IF;
    INSERT INTO et_resource(name,description) VALUES ('securityAudit','Read security change history') RETURNING id INTO audit;
    INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
    SELECT sys_group, resource_id, read_level, global_scope
    FROM (VALUES (diagnostic), (audit)) AS desired(resource_id)
    WHERE NOT EXISTS (
        SELECT FROM st_group_resource g WHERE g.group_id=sys_group AND g.resource_id=desired.resource_id
        AND g.access_level_id=read_level AND g.access_scope_id=global_scope
    );
END
$audit$;
