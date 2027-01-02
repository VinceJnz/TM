\set ON_ERROR_STOP on
BEGIN;

-- Serialize operator bootstrap attempts for this installation.
SELECT pg_advisory_xact_lock(hashtext('tm.bootstrap-sysadmin'));
SELECT set_config('tm.change_reason', 'Bootstrap first SysAdmin', true);
SELECT set_config('tm.bootstrap_username', :'username', true);

DO $$
DECLARE
    sysadmin_id integer;
    account_id integer;
    active_id integer;
    verified_id integer;
BEGIN
    SELECT id INTO STRICT active_id FROM et_user_account_status WHERE system_key='active';
    SELECT id INTO STRICT verified_id FROM et_user_account_status WHERE system_key='verified';
    IF NOT has_required_sysadmin_grants() THEN
        RAISE EXCEPTION 'Required SysAdmin permissions are missing';
    END IF;
    SELECT id INTO STRICT sysadmin_id FROM st_group WHERE system_key = 'sysadmin';
    IF EXISTS (
        SELECT 1 FROM st_user_group m
        JOIN st_users u ON u.id = m.user_id
        WHERE m.group_id = sysadmin_id AND u.user_account_status_id = active_id
    ) THEN
        RAISE EXCEPTION 'An active SysAdmin already exists';
    END IF;

    SELECT id INTO account_id FROM st_users
    WHERE lower(username) = lower(current_setting('tm.bootstrap_username'))
      AND user_account_status_id = verified_id
    FOR UPDATE;
    IF account_id IS NULL THEN
        RAISE EXCEPTION 'Expected a verified account awaiting activation';
    END IF;

    UPDATE st_users SET user_account_status_id = active_id WHERE id = account_id;
    INSERT INTO st_user_group (user_id, group_id)
    SELECT account_id, sysadmin_id WHERE NOT EXISTS (
        SELECT 1 FROM st_user_group WHERE user_id=account_id AND group_id=sysadmin_id
    );
    IF NOT has_active_sysadmin() OR NOT has_effective_security_admin() THEN
        RAISE EXCEPTION 'SysAdmin bootstrap verification failed';
    END IF;
END;
$$;

COMMIT;
