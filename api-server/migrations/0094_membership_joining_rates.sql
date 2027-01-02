-- One membership fee per age band for both initial and subsequent terms.
-- The compatibility view can contain either or both legacy member flags.
-- Quote each matching variant once. No rate, term or purchase is rewritten.
DO $migration$
DECLARE
    app text := quote_ident(current_schema());
    routine oid;
    body text;
    updated text;
BEGIN
    SELECT oid,prosrc INTO STRICT routine,body FROM pg_proc
        WHERE pronamespace=current_schema()::regnamespace AND proname='membership_offers'
          AND proowner=current_user::regrole AND proconfig=ARRAY['search_path=pg_catalog'];
    updated := replace(body,
        replace($old$JOIN __app__.at_tm2_variant_rates AS rate ON rate.age_group_id = age_group.id
        AND rate.is_member = (__app__.is_member_on(account.id,quoted_on))$old$,'__app__',app),
        replace($new$JOIN (SELECT DISTINCT age_group_id,variant_id FROM __app__.at_tm2_variant_rates) AS rate
        ON rate.age_group_id = age_group.id$new$,'__app__',app));
    IF updated=body THEN RAISE EXCEPTION 'Unexpected membership offer routine'; END IF;
    EXECUTE replace(pg_get_functiondef(routine),body,updated);
END
$migration$;
