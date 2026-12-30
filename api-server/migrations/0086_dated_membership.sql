-- Resolve the existing status once. A display-name change must not change
-- eligibility or strand a paid term. Never infer membership from a numeric ID.
CREATE TABLE st_membership_policy (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    member_status_id integer NOT NULL REFERENCES et_member_status(id)
);
INSERT INTO st_membership_policy(member_status_id)
SELECT id FROM et_member_status
WHERE lower(trim(status))='member'
   OR (lower(trim(status))='yes'
       AND EXISTS (SELECT FROM et_member_status WHERE lower(trim(status))='no')
       AND NOT EXISTS (SELECT FROM et_member_status WHERE lower(trim(status))='member'));
DO $migration$
DECLARE
    app text := quote_ident(current_schema());
    change record;
    routine oid;
    old_body text;
    new_body text;
BEGIN
    IF NOT EXISTS (SELECT FROM st_membership_policy) THEN
        RAISE EXCEPTION 'Identify the member status before converting this installation';
    END IF;
    EXECUTE replace($ddl$
CREATE FUNCTION __app__.is_member_on(account_id integer, service_date date)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $fn$
    SELECT EXISTS (
        SELECT FROM __app__.st_users u
        JOIN __app__.st_membership_policy p ON p.member_status_id=u.member_status_id
        WHERE u.id=account_id AND (u.membership_validity @> service_date OR EXISTS (
            SELECT FROM __app__.at_tm2_membership_terms t
            WHERE t.user_id=u.id AND t.revoked_at IS NULL AND t.valid_dates @> service_date
        ))
    )
$fn$;
REVOKE ALL ON FUNCTION __app__.is_member_on(integer,date) FROM PUBLIC;
$ddl$, '__app__',app);

    -- Change only the eligibility predicates in the known 0084 routines.
    -- Keep all other checks, ACLs, signatures and time-zone conversions.
    FOR change IN SELECT * FROM (VALUES
        ('create_event_draft', $old$lower(membership.status) = 'member' AND lower(status.status) = 'active'
          AND (account.membership_validity @> starts_on OR EXISTS (
              SELECT 1 FROM __app__.at_tm2_membership_terms AS term
              WHERE term.user_id = account.id AND term.revoked_at IS NULL AND term.valid_dates @> starts_on
          ))$old$,
         $new$lower(status.status) = 'active'
          AND __app__.is_member_on(account.id, starts_on)$new$),
        ('publish_event', $old$lower(membership.status) = 'member' AND lower(status.status) = 'active'
          AND (account.membership_validity @> (event_record.starts_at AT TIME ZONE event_record.time_zone)::date
            OR EXISTS (
                SELECT 1 FROM __app__.at_tm2_membership_terms AS term
                WHERE term.user_id = account.id AND term.revoked_at IS NULL
                  AND term.valid_dates @> (event_record.starts_at AT TIME ZONE event_record.time_zone)::date
            ))$old$,
         $new$lower(status.status) = 'active'
          AND __app__.is_member_on(account.id,(event_record.starts_at AT TIME ZONE event_record.time_zone)::date)$new$),
        ('event_participant_eligibility', $old$lower(membership.status) = 'member'
            AND (COALESCE(account.membership_validity @> event_date, false) OR EXISTS (
                SELECT 1 FROM __app__.at_tm2_membership_terms AS term WHERE term.user_id = account.id
                  AND term.revoked_at IS NULL AND term.valid_dates @> event_date
            ))$old$,
         $new$__app__.is_member_on(account.id,event_date)$new$),
        ('direct_booking_offers', $old$lower(member_status.status) = 'member' AND (
                        COALESCE(account.membership_validity @> used_on, false) OR EXISTS (
                            SELECT 1 FROM __app__.at_tm2_membership_terms AS term
                            WHERE term.user_id = account.id AND term.revoked_at IS NULL AND term.valid_dates @> used_on
                        )
                      )$old$,
         $new$__app__.is_member_on(account.id,used_on)$new$),
        ('membership_offers', $old$lower(status.status) = 'member'
                              AND COALESCE(account.membership_validity @> quoted_on, false)$old$,
         $new$__app__.is_member_on(account.id,quoted_on)$new$),
        ('event_admin_choices', $old$lower(membership.status) = 'member'$old$,
         $new$membership.id = (SELECT member_status_id FROM __app__.st_membership_policy)$new$),
        ('finalize_membership_purchase', $old$SELECT id INTO STRICT member_status FROM __app__.et_member_status WHERE lower(status) = 'member';$old$,
         $new$SELECT member_status_id INTO STRICT member_status FROM __app__.st_membership_policy;$new$)
    ) AS replacements(fn, original, replacement) LOOP
        SELECT oid,prosrc INTO STRICT routine,old_body FROM pg_proc
          WHERE pronamespace=current_schema()::regnamespace AND proname=change.fn
            AND proowner=current_user::regrole AND proconfig=ARRAY['search_path=pg_catalog'];
        new_body := replace(old_body,replace(change.original,'__app__',app),
                                     replace(change.replacement,'__app__',app));
        IF old_body=new_body THEN
            RAISE EXCEPTION 'Unexpected membership rule in %', change.fn;
        END IF;
        EXECUTE replace(pg_get_functiondef(routine),old_body,new_body);
    END LOOP;
END
$migration$;
