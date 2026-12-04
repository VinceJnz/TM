package migrations

import (
	"context"
	"errors"

	"api-server/v2/modelMethods/tm2cycles"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

var tm2RuntimeFunctions = []string{
	"membership_offers(integer,date)",
	"start_membership_checkout(integer,bigint,bigint,bigint,text,date,date,timestamptz)",
	"create_event_draft(text,text,integer,integer,timestamptz,timestamptz,text,timestamptz,timestamptz,timestamptz,integer,integer)",
	"reserve_event_product(bigint,bigint,bigint[],boolean)",
	"create_catalogue_product(jsonb)",
	"list_catalogue_products(bigint,integer,integer)",
	"publish_questionnaire(bigint,integer,text,jsonb,integer)",
	"retire_questionnaire(bigint)",
	"publish_event(bigint,bigint,bigint)",
	"event_admin_choices()",
	"event_product_summaries(bigint)",
	"direct_booking_offers(integer,date)",
	"create_direct_booking_draft(integer,bigint,date,date,integer,bigint,text)",
	"list_my_bookings(integer,bigint,integer,integer)",
	"prepare_booking_checkout(bigint,integer,bigint,text,timestamptz)",
	"attach_booking_checkout(bigint,text)",
	"settle_booking_checkout(bigint,text,bigint,text,timestamptz)",
	"expire_booking_checkout(bigint,text,timestamptz)",
	"bookable_events()",
	"event_booking_form(bigint)",
	"event_participant_offers(bigint,integer,integer,date)",
	"search_event_participants(integer,text)",
	"create_event_booking_draft(bigint,integer,bigint,jsonb)",
	"accessible_response_events(integer)",
	"read_event_responses(bigint,integer,bigint,integer)",
	"set_event_response_hold(bigint,integer,boolean)",
	"purge_expired_event_responses(integer)",
	"event_booking_cancellation_details(bigint,integer)",
	"committee_cancellation_candidates(integer)",
	"cancel_event_participant(bigint,bigint,integer,bigint,bigint,text)",
	"claim_cancellation_refund()",
	"record_cancellation_refund(bigint,text,text)",
	"attach_membership_checkout(bigint,text)",
	"finalize_verified_membership_checkout(bigint,text,bigint,text,timestamptz)",
	"expire_verified_membership_checkout(bigint,text,timestamptz)",
	"complete_free_membership_checkout(integer,bigint,bigint,text,date,date,timestamptz)",
	"claim_checkout_recovery(boolean)",
	"close_uncreated_checkout(bigint,boolean)",
	"start_manual_membership_payment(integer,bigint,bigint,bigint,date,date,timestamptz)",
	"manual_membership_payments_for(integer)",
	"record_manual_membership_payment(bigint,integer,bigint,date,text)",
}

var tm2ReadTables = []string{"events", "questionnaires", "questionnaire_revisions"}

func grantTM2CycleAccess(ctx context.Context, tx *sqlx.Tx, role string) error {
	var namespace string
	if err := tx.GetContext(ctx, &namespace, tm2cycles.NamespaceQuery); err != nil {
		return err
	}
	schema, name := pq.QuoteIdentifier(namespace), pq.QuoteIdentifier(role)
	table := schema + ".membership_cycles"
	if _, err := tx.ExecContext(ctx, "REVOKE ALL ON SCHEMA "+schema+" FROM "+name+
		"; REVOKE ALL ON "+table+" FROM "+name+
		"; GRANT USAGE ON SCHEMA "+schema+" TO "+name+
		"; GRANT SELECT, INSERT ON "+table+" TO "+name); err != nil {
		return err
	}
	for _, table := range tm2ReadTables {
		object := schema + "." + pq.QuoteIdentifier(table)
		if _, err := tx.ExecContext(ctx, "REVOKE ALL ON "+object+" FROM "+name+
			"; GRANT SELECT ON "+object+" TO "+name); err != nil {
			return err
		}
	}
	for _, function := range tm2RuntimeFunctions {
		if _, err := tx.ExecContext(ctx, "GRANT EXECUTE ON FUNCTION "+schema+"."+function+" TO "+name); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "REVOKE EXECUTE ON FUNCTION "+schema+
		".reserve_event_product_dates(bigint,bigint,bigint[],boolean), "+schema+
		".finalize_membership_purchase(bigint,text,bigint,text,timestamptz), "+schema+
		".expire_membership_checkout(bigint,timestamptz), "+schema+
		".prepare_booking_checkout_stock(bigint,integer,bigint,text,timestamptz) FROM "+name); err != nil {
		return err
	}
	return checkTM2CycleAccess(ctx, tx, role)
}

func checkTM2CycleAccess(ctx context.Context, tx *sqlx.Tx, role string) error {
	var namespace string
	if err := tx.GetContext(ctx, &namespace, tm2cycles.NamespaceQuery); err != nil {
		return err
	}
	var allowed bool
	err := tx.GetContext(ctx, &allowed, `SELECT
		has_schema_privilege($1,$2,'USAGE')
		AND NOT has_schema_privilege($1,$2,'CREATE')
		AND NOT has_schema_privilege($1,$2,'USAGE WITH GRANT OPTION')
		AND has_table_privilege($1,$3,'SELECT')
		AND has_table_privilege($1,$3,'INSERT')
		AND NOT has_table_privilege($1,$3,'DELETE,TRUNCATE,TRIGGER,SELECT WITH GRANT OPTION,INSERT WITH GRANT OPTION')
		AND NOT has_any_column_privilege($1,$3,'UPDATE,REFERENCES')`,
		role, namespace, pq.QuoteIdentifier(namespace)+".membership_cycles")
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("unexpected effective privileges for TM2 membership cycles")
	}
	for _, table := range tm2ReadTables {
		err = tx.GetContext(ctx, &allowed, `SELECT has_table_privilege($1,$2,'SELECT')
			AND NOT has_table_privilege($1,$2,'DELETE,TRUNCATE,TRIGGER,SELECT WITH GRANT OPTION')
			AND NOT has_any_column_privilege($1,$2,'INSERT,UPDATE,REFERENCES')`,
			role, pq.QuoteIdentifier(namespace)+"."+pq.QuoteIdentifier(table))
		if err != nil {
			return err
		}
		if !allowed {
			return errors.New("unexpected effective privileges for TM2 read tables")
		}
	}
	for _, function := range tm2RuntimeFunctions {
		err := tx.GetContext(ctx, &allowed, `SELECT has_function_privilege($1,$2,'EXECUTE')
			AND NOT has_function_privilege($1,$2,'EXECUTE WITH GRANT OPTION')`,
			role, pq.QuoteIdentifier(namespace)+"."+function)
		if err != nil {
			return err
		}
		if !allowed {
			return errors.New("unexpected effective privileges for TM2 functions")
		}
	}
	err = tx.GetContext(ctx, &allowed, `SELECT NOT EXISTS (
		SELECT 1 FROM unnest($2::text[]) AS signatures(signature) WHERE has_function_privilege($1,signature,'EXECUTE')
	)`, role, pq.Array([]string{
		pq.QuoteIdentifier(namespace) + ".reserve_event_product_dates(bigint,bigint,bigint[],boolean)",
		pq.QuoteIdentifier(namespace) + ".prepare_booking_checkout_stock(bigint,integer,bigint,text,timestamptz)",
		pq.QuoteIdentifier(namespace) + ".event_participant_eligibility(integer,integer,date,date)",
		pq.QuoteIdentifier(namespace) + ".finalize_membership_purchase(bigint,text,bigint,text,timestamptz)",
		pq.QuoteIdentifier(namespace) + ".expire_membership_checkout(bigint,timestamptz)",
	}))
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("runtime can bypass TM2 stock, eligibility, or payment checks")
	}
	return nil
}
