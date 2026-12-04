INSERT INTO et_resource (name)
SELECT 'tm2MembershipCycles'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name) = 'tm2membershipcycles');

INSERT INTO st_group_resource (group_id, resource_id, access_level_id, access_scope_id)
SELECT groups.id, resource.id, method.id, scope.id
FROM st_group AS groups
CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method
CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('admin', 'sysadmin')
  AND lower(resource.name) = 'tm2membershipcycles'
  AND lower(method.name) IN ('get', 'post')
  AND lower(scope.name) = 'any'
ON CONFLICT DO NOTHING;
