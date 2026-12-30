-- Use an explicit alias for the insert target. The former implicit
-- questionnaires.id qualifier no longer matches the destination table.
DO $migration$
BEGIN
    EXECUTE replace($definition$
CREATE OR REPLACE FUNCTION __app__.publish_questionnaire(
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
        INSERT INTO __app__.at_tm2_questionnaires AS library (name, draft_questions)
        VALUES (questionnaire_name, definition) RETURNING library.id INTO library_id;
        latest := 0;
    ELSE
        SELECT library.id INTO library_id FROM __app__.at_tm2_questionnaires AS library
        WHERE library.id = requested_id AND library.retired_at IS NULL FOR UPDATE;
        IF NOT FOUND THEN
            RETURN;
        END IF;
        SELECT COALESCE(max(existing.revision), 0) INTO latest FROM __app__.at_tm2_questionnaire_revisions AS existing
        WHERE existing.questionnaire_id = library_id;
        IF latest <> expected_version THEN
            RETURN;
        END IF;
        UPDATE __app__.at_tm2_questionnaires AS library
        SET name = questionnaire_name, draft_questions = definition, version = library.version + 1
        WHERE library.id = library_id;
    END IF;
    RETURN QUERY INSERT INTO __app__.at_tm2_questionnaire_revisions AS published
        (questionnaire_id, revision, questions, published_by)
    VALUES (library_id, latest + 1, definition, actor)
    RETURNING published.id, published.questionnaire_id, questionnaire_name, published.revision, false;
END
$publish$;
$definition$, '__app__', quote_ident(current_schema()));
END
$migration$;
