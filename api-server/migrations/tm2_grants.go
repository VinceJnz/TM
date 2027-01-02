package migrations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

var tm2RuntimeFunctions = []string{
	"plan_event(text,bigint,bigint,jsonb)",
	"trip_updates_for(integer)",
	"respond_to_trip(bigint,integer,bigint,bigint,text,text)",
	"volunteer_for_trip(bigint,integer,boolean)",
	"reserve_planned_product(bigint,bigint,bigint[],boolean,bigint)",
	"event_has_bookings(bigint)",
	"membership_offers(integer,date)",
	"membership_summary(integer,date)",
	"membership_history_for(integer)",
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

var tm2InternalFunctions = []string{
	"assign_catalogue_rate(bigint,text,text,bigint,text)",
	"insert_catalogue_variant()",
	"touch_fee_modified_at()",
	"is_member_on(integer,date)",
	"require_membership_approval()",
	"reserve_event_product_dates(bigint,bigint,bigint[],boolean)",
	"prepare_booking_checkout_stock(bigint,integer,bigint,text,timestamptz)",
	"event_participant_eligibility(integer,integer,date,date)",
	"finalize_membership_purchase(bigint,text,bigint,text,timestamptz)",
	"expire_membership_checkout(bigint,timestamptz)",
	"claim_booking_stock(bigint,integer,timestamptz)",
	"event_response_committee(integer,integer)",
	"event_response_deadline(timestamptz,text,integer)",
	"participant_cancellation_penalty(bigint,timestamptz,timestamptz,integer)",
	"prepare_membership_purchase(integer,bigint,bigint,bigint,date,date,timestamptz)",
	"quote_membership(bigint,bigint,date)",
}

// Archived functions exist only on installations that ran the retired experiment.
func functionPolicy(ctx context.Context, tx *sqlx.Tx) (map[string]bool, error) {
	var namespace string
	if err := tx.GetContext(ctx, &namespace, "SELECT current_schema()"); err != nil {
		return nil, err
	}
	schema := pq.QuoteIdentifier(namespace) + "."
	policy := map[string]bool{}
	for _, signature := range tm2RuntimeFunctions {
		policy[schema+signature] = true
	}
	for _, signature := range tm2InternalFunctions {
		policy[schema+signature] = false
	}
	var archived []string
	if err := tx.SelectContext(ctx, &archived, `SELECT quote_ident(n.nspname)||'.'||quote_ident(p.proname)||'('||oidvectortypes(p.proargtypes)||')'
		FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
		WHERE n.nspname=current_schema() AND p.proname IN ('trial_inventory_rate_covers','trial_protect_published_inventory_rate')`); err != nil {
		return nil, err
	}
	for _, signature := range archived {
		policy[signature] = false
	}
	return policy, nil
}

func grantTM2Functions(ctx context.Context, tx *sqlx.Tx, role string) error {
	policy, err := functionPolicy(ctx, tx)
	if err != nil {
		return err
	}
	for signature, allowed := range policy {
		stmt := "REVOKE ALL ON FUNCTION " + signature + " FROM " + pq.QuoteIdentifier(role)
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
		if allowed {
			if _, err := tx.ExecContext(ctx, "GRANT EXECUTE ON FUNCTION "+signature+" TO "+pq.QuoteIdentifier(role)); err != nil {
				return err
			}
		}
	}
	return checkTM2Functions(ctx, tx, role)
}

func checkTM2Functions(ctx context.Context, tx *sqlx.Tx, role string) error {
	policy, err := functionPolicy(ctx, tx)
	if err != nil {
		return err
	}
	var safe bool
	if err := tx.GetContext(ctx, &safe, `SELECT NOT has_schema_privilege($1,current_schema(),'USAGE WITH GRANT OPTION')`, role); err != nil {
		return err
	}
	if !safe {
		return errors.New("runtime may delegate schema usage")
	}
	for signature, allowed := range policy {
		err = tx.GetContext(ctx, &safe, `SELECT has_function_privilege($1,p.oid,'EXECUTE') = $3
			AND NOT has_function_privilege($1,p.oid,'EXECUTE WITH GRANT OPTION')
			AND NOT EXISTS (SELECT FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) a WHERE a.grantee=0)
			AND (NOT p.prosecdef OR p.proconfig=ARRAY['search_path=pg_catalog'])
			FROM pg_proc p WHERE p.oid=$2::regprocedure`, role, signature, allowed)
		if err != nil {
			return err
		}
		if !safe {
			return fmt.Errorf("unexpected privileges or search path for %s", signature)
		}
	}
	return nil
}
