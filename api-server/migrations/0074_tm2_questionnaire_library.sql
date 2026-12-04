DO $migration$
DECLARE
    ns text := quote_ident(CASE current_schema()
        WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END);
    shared text := quote_ident(current_schema());
BEGIN
    EXECUTE replace(replace($ddl$
CREATE FUNCTION __tm2__.publish_questionnaire(
    requested_id bigint, expected_version integer, questionnaire_name text, definition jsonb, actor integer
)
RETURNS TABLE (id bigint, questionnaire_id bigint, name text, revision integer, retired boolean)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $publish$
DECLARE
    library_id bigint;
    latest integer;
BEGIN
    IF requested_id = 0 THEN
        IF expected_version <> 0 THEN
            RETURN;
        END IF;
        INSERT INTO __tm2__.questionnaires (name, draft_questions)
        VALUES (questionnaire_name, definition) RETURNING questionnaires.id INTO library_id;
        latest := 0;
    ELSE
        SELECT library.id INTO library_id FROM __tm2__.questionnaires AS library
        WHERE library.id = requested_id AND library.retired_at IS NULL FOR UPDATE;
        IF NOT FOUND THEN
            RETURN;
        END IF;
        SELECT COALESCE(max(existing.revision), 0) INTO latest FROM __tm2__.questionnaire_revisions AS existing
        WHERE existing.questionnaire_id = library_id;
        IF latest <> expected_version THEN
            RETURN;
        END IF;
        UPDATE __tm2__.questionnaires AS library
        SET name = questionnaire_name, draft_questions = definition, version = library.version + 1
        WHERE library.id = library_id;
    END IF;
    RETURN QUERY INSERT INTO __tm2__.questionnaire_revisions AS published
        (questionnaire_id, revision, questions, published_by)
    VALUES (library_id, latest + 1, definition, actor)
    RETURNING published.id, published.questionnaire_id, questionnaire_name, published.revision, false;
END
$publish$;

CREATE FUNCTION __tm2__.retire_questionnaire(requested_id bigint)
RETURNS boolean
LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog
AS $retire$
    UPDATE __tm2__.questionnaires
    SET retired_at = now(), version = version + 1
    WHERE id = requested_id AND retired_at IS NULL
    RETURNING true;
$retire$;

CREATE FUNCTION __tm2__.publish_event(requested_event bigint, requested_revision bigint, expected_version bigint)
RETURNS text
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $event$
DECLARE
    event_record __tm2__.events%ROWTYPE;
BEGIN
    SELECT * INTO event_record FROM __tm2__.events WHERE id = requested_event FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'missing';
    END IF;
    IF event_record.version <> expected_version OR event_record.state <> 'draft' THEN
        RETURN 'stale';
    END IF;
    IF event_record.booking_closes_at <= statement_timestamp() THEN
        RETURN 'invalid';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM __shared__.st_users AS account
        JOIN __shared__.et_member_status AS membership ON membership.id = account.member_status_id
        JOIN __shared__.et_user_account_status AS status ON status.id = account.user_account_status_id
        WHERE account.id = event_record.leader_user_id
          AND lower(membership.status) = 'member' AND lower(status.status) = 'active'
          AND (account.membership_validity @> (event_record.starts_at AT TIME ZONE event_record.time_zone)::date
            OR EXISTS (
                SELECT 1 FROM __tm2__.membership_terms AS term
                WHERE term.user_id = account.id AND term.revoked_at IS NULL
                  AND term.valid_dates @> (event_record.starts_at AT TIME ZONE event_record.time_zone)::date
            ))
    ) THEN
        RETURN 'invalid';
    END IF;
    PERFORM 1 FROM __tm2__.questionnaires AS library
    JOIN __tm2__.questionnaire_revisions AS revision ON revision.questionnaire_id = library.id
    WHERE revision.id = requested_revision AND library.retired_at IS NULL
    FOR SHARE OF library;
    IF NOT FOUND OR NOT EXISTS (
        SELECT 1 FROM __tm2__.event_products AS assignment
        JOIN __tm2__.products AS product ON product.id = assignment.product_id AND product.state = 'published'
        JOIN __tm2__.event_variants AS offer ON offer.event_id = assignment.event_id AND offer.product_id = assignment.product_id
        JOIN __tm2__.variants AS variant ON variant.id = offer.variant_id AND variant.retired_at IS NULL
        WHERE assignment.event_id = requested_event AND assignment.required_per_participant
    ) THEN
        RETURN 'invalid';
    END IF;
    UPDATE __tm2__.events SET state = 'published', questionnaire_revision_id = requested_revision, version = version + 1
    WHERE id = requested_event;
    RETURN 'published';
END
$event$;

REVOKE EXECUTE ON FUNCTION __tm2__.publish_questionnaire(bigint,integer,text,jsonb,integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.retire_questionnaire(bigint) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION __tm2__.publish_event(bigint,bigint,bigint) FROM PUBLIC;
$ddl$, '__tm2__', ns), '__shared__', shared);
END
$migration$;

INSERT INTO et_resource (name)
SELECT 'tm2Questionnaires'
WHERE NOT EXISTS (SELECT 1 FROM et_resource WHERE lower(name) = 'tm2questionnaires');

INSERT INTO st_group_resource (group_id, resource_id, access_level_id, access_scope_id)
SELECT groups.id, resource.id, method.id, scope.id
FROM st_group AS groups
CROSS JOIN et_resource AS resource
CROSS JOIN et_access_level AS method
CROSS JOIN et_access_scope AS scope
WHERE groups.system_key IN ('admin', 'sysadmin')
  AND lower(resource.name) = 'tm2questionnaires'
  AND lower(method.name) IN ('get', 'post', 'put', 'delete')
  AND lower(scope.name) = 'any'
ON CONFLICT DO NOTHING;
