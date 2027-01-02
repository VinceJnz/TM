-- Adopt the pre-0096 catalogue once. Names become editable display labels.
-- Unrecognised legacy rows keep their references but cannot authorise a route.
SELECT set_config('search_path', format('%I, pg_temp', current_schema()), true);

ALTER TABLE et_resource ADD COLUMN system_key text UNIQUE;
ALTER TABLE et_access_level ADD COLUMN system_key text UNIQUE;
ALTER TABLE et_access_scope ADD COLUMN system_key text UNIQUE;
ALTER TABLE et_user_account_status ADD COLUMN system_key text UNIQUE;

DO $$
DECLARE
    key text;
BEGIN
    FOREACH key IN ARRAY ARRAY[
        'auth',
        'bookingPeople',
        'bookings',
        'bookingStatus',
        'bookingVouchers',
        'gmailcert',
        'myBookings',
        'myProfile',
        'operations',
        'payments',
        'questionnaires',
        'refunds',
        'seasons',
        'securityAccessLevel',
        'securityAccessScope',
        'securityAudit',
        'securityGroup',
        'securityGroupResource',
        'securityResource',
        'securityUserGroup',
        'siteAppearance',
        'tm2Bookings',
        'tm2CancellationExceptions',
        'tm2Catalogue',
        'tm2EventResponses',
        'tm2Events',
        'tm2ManualMembershipPayments',
        'tm2MembershipApprovals',
        'tm2MembershipCycles',
        'tm2MembershipOffers',
        'tm2MembershipPolicy',
        'tm2Questionnaires',
        'tripCostGroups',
        'tripCosts',
        'tripDifficulty',
        'trips',
        'tripsReport',
        'tripStatus',
        'tripType',
        'userAccountStatus',
        'userAgeGroups',
        'userMemberStatus',
        'users'
    ] LOOP
        UPDATE et_resource SET system_key=key WHERE lower(name)=lower(key);
        IF NOT FOUND THEN RAISE EXCEPTION 'Missing permission resource %', key; END IF;
    END LOOP;
    FOREACH key IN ARRAY ARRAY['GET','POST','PUT','DELETE'] LOOP
        UPDATE et_access_level SET system_key=key WHERE upper(name)=key;
        IF NOT FOUND THEN RAISE EXCEPTION 'Missing permission method %', key; END IF;
    END LOOP;
    FOREACH key IN ARRAY ARRAY['any','own'] LOOP
        UPDATE et_access_scope SET system_key=key WHERE lower(name)=key;
        IF NOT FOUND THEN RAISE EXCEPTION 'Missing permission scope %', key; END IF;
    END LOOP;
    FOREACH key IN ARRAY ARRAY['verified','active'] LOOP
        UPDATE et_user_account_status SET system_key=key WHERE lower(status)=key;
        IF NOT FOUND THEN RAISE EXCEPTION 'Missing account status %', key; END IF;
    END LOOP;
END;
$$;

CREATE FUNCTION protect_permission_key() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.system_key IS NULL THEN RETURN OLD; END IF;
    ELSIF TG_OP = 'INSERT' THEN
        IF NEW.system_key IS NULL THEN RETURN NEW; END IF;
    ELSIF NEW.system_key IS NOT DISTINCT FROM OLD.system_key
          AND (OLD.system_key IS NULL OR NEW.id = OLD.id) THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'System references are managed by migrations'
        USING ERRCODE='23514', CONSTRAINT='protected_permission_key';
END;
$$;

CREATE TRIGGER protect_permission_key BEFORE INSERT OR UPDATE OR DELETE ON et_resource
FOR EACH ROW EXECUTE FUNCTION protect_permission_key();
CREATE TRIGGER protect_permission_key BEFORE INSERT OR UPDATE OR DELETE ON et_access_level
FOR EACH ROW EXECUTE FUNCTION protect_permission_key();
CREATE TRIGGER protect_permission_key BEFORE INSERT OR UPDATE OR DELETE ON et_access_scope
FOR EACH ROW EXECUTE FUNCTION protect_permission_key();
CREATE TRIGGER protect_permission_key BEFORE INSERT OR UPDATE OR DELETE ON et_user_account_status
FOR EACH ROW EXECUTE FUNCTION protect_permission_key();

-- Frozen policy snapshot. Future changes require a forward migration.
CREATE FUNCTION required_sysadmin_grants()
RETURNS TABLE(resource text, method text, scope text)
LANGUAGE sql IMMUTABLE AS $$
    VALUES ('operations','GET','any'),
           ('securityAccessLevel','GET','any'),
           ('securityAccessScope','GET','any'),
           ('securityAudit','GET','any'),
           ('securityGroup','GET','any'),
           ('securityGroup','POST','any'),
           ('securityGroup','PUT','any'),
           ('securityGroup','DELETE','any'),
           ('securityGroupResource','GET','any'),
           ('securityGroupResource','POST','any'),
           ('securityGroupResource','PUT','any'),
           ('securityGroupResource','DELETE','any'),
           ('securityResource','GET','any'),
           ('securityUserGroup','GET','any'),
           ('securityUserGroup','POST','any'),
           ('securityUserGroup','PUT','any'),
           ('securityUserGroup','DELETE','any'),
           ('users','GET','any'),
           ('users','POST','any'),
           ('users','PUT','any');
$$;

CREATE FUNCTION has_required_sysadmin_grants() RETURNS boolean
LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
    SELECT NOT EXISTS (
        SELECT resource, method, scope FROM required_sysadmin_grants()
        EXCEPT
        SELECT r.system_key, l.system_key, s.system_key
        FROM st_group_resource gr JOIN st_group g ON g.id=gr.group_id
        JOIN et_resource r ON r.id=gr.resource_id
        JOIN et_access_level l ON l.id=gr.access_level_id
        JOIN et_access_scope s ON s.id=gr.access_scope_id
        WHERE g.system_key='sysadmin'
    );
$$;

CREATE FUNCTION has_active_sysadmin() RETURNS boolean
LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
    SELECT EXISTS (
        SELECT 1 FROM st_users u JOIN et_user_account_status a ON a.id=u.user_account_status_id
        JOIN st_user_group m ON m.user_id=u.id JOIN st_group g ON g.id=m.group_id
        WHERE a.system_key='active' AND g.system_key='sysadmin'
    );
$$;

CREATE OR REPLACE FUNCTION has_effective_security_admin() RETURNS boolean
LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
    SELECT EXISTS (
        SELECT u.id
        FROM st_users u JOIN et_user_account_status status ON status.id=u.user_account_status_id
        JOIN st_user_group m ON m.user_id=u.id
        JOIN st_group_resource gr ON gr.group_id=m.group_id
        JOIN et_resource r ON r.id=gr.resource_id
        JOIN et_access_level l ON l.id=gr.access_level_id
        JOIN et_access_scope s ON s.id=gr.access_scope_id
        WHERE status.system_key='active' AND s.system_key='any'
          AND r.system_key IN ('securityGroup','securityGroupResource','securityUserGroup')
          AND l.system_key IN ('GET','POST','PUT','DELETE')
        GROUP BY u.id HAVING count(DISTINCT (r.system_key,l.system_key))=12
    );
$$;

-- Existing installations are checked, never silently re-granted access.
DO $$
BEGIN
    IF NOT has_required_sysadmin_grants() THEN
        RAISE EXCEPTION 'Missing required SysAdmin permissions. Review grants before upgrade.';
    END IF;
    IF (SELECT armed FROM st_security_admin_guard WHERE singleton) AND NOT has_effective_security_admin() THEN
        RAISE EXCEPTION 'Missing active security administrator';
    END IF;
END;
$$;

ALTER TABLE st_security_admin_guard ADD COLUMN sysadmin_armed boolean NOT NULL DEFAULT false;
UPDATE st_security_admin_guard SET sysadmin_armed=has_active_sysadmin();

-- Keep 0039's serialized, deferred last-administrator check across all groups.
-- Also protect the first active built-in SysAdmin once one has been assigned.
CREATE OR REPLACE FUNCTION enforce_security_admin_guard() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
DECLARE
    was_armed boolean;
    sys_armed boolean;
    effective boolean;
    active_sys boolean;
BEGIN
    UPDATE st_security_admin_guard SET armed=armed WHERE singleton
    RETURNING armed,sysadmin_armed INTO STRICT was_armed,sys_armed;

    effective := has_effective_security_admin();
    active_sys := has_active_sysadmin();
    IF (was_armed AND NOT effective) OR (sys_armed AND NOT active_sys) THEN
        RAISE EXCEPTION 'An active security administrator must remain'
            USING ERRCODE='23514', CONSTRAINT='effective_security_admin_required';
    END IF;
    IF TG_TABLE_NAME='st_group_resource' AND NOT has_required_sysadmin_grants() THEN
        RAISE EXCEPTION 'A required SysAdmin permission cannot be removed'
            USING ERRCODE='23514', CONSTRAINT='required_sysadmin_grant';
    END IF;
    IF (effective AND NOT was_armed) OR (active_sys AND NOT sys_armed) THEN
        UPDATE st_security_admin_guard SET armed=effective,sysadmin_armed=active_sys WHERE singleton;
    END IF;
    RETURN NULL;
END;
$$;
