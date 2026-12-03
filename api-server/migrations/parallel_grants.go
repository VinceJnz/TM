package migrations

import (
	"api-server/v2/internal/bookingschema"
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

func configureParallelBookingAccess(ctx context.Context, tx *sqlx.Tx, mainSchema, role string, grant bool) error {
	schema := bookingschema.Name(mainSchema)
	namespace, target := pq.QuoteIdentifier(schema), pq.QuoteIdentifier(role)
	policy := map[string]string{"at_trips": "SELECT,INSERT,UPDATE (title,start_date,end_date,requirements,max_participants,require_acknowledgement,paid_entry,leader_approval,published,version)", "at_trip_attendance": "SELECT,INSERT,DELETE", "at_inventory": "SELECT,INSERT,UPDATE (name,location,retired,version)", "et_inventory_categories": "SELECT,INSERT", "at_trip_entry_prices": "SELECT,INSERT", "at_lodge_allocations": "SELECT,INSERT,UPDATE (released_at)", "at_trip_inventory_variants": "SELECT,INSERT,DELETE,UPDATE (member_status_id,age_group_id,allocation_id)", "at_trip_inventory_selections": "SELECT,INSERT,DELETE,UPDATE (variant_id,units,preview_minor)", "at_inventory_variants": "SELECT,INSERT,UPDATE (name,sku,description_choices,charging_unit,member_only,member_status_id,age_group_id,season_id,retired,version)", "at_inventory_variant_prices": "SELECT,INSERT,DELETE,UPDATE (published)", "at_booking_orders": "SELECT,INSERT,UPDATE (status,refunded_minor,expires_at,reviewed_by,reviewed_at)", "at_inventory_quote_lines": "SELECT,INSERT", "at_reservation_checkout": "SELECT,INSERT,UPDATE (session_id,checkout_url,state,reconcile_after)", "at_reservation_payments": "SELECT,INSERT", "at_inventory_vouchers": "SELECT,INSERT", "at_inventory_voucher_uses": "SELECT,INSERT,UPDATE (state)", "at_reservation_refunds": "SELECT,INSERT", "at_membership_plans": "SELECT,INSERT", "at_membership_prices": "SELECT,INSERT", "at_membership_order_people": "SELECT,INSERT", "at_trip_entry_variants": "SELECT,INSERT", "at_trip_order_people": "SELECT,INSERT"}
	tables := []string{"at_trips", "at_trip_attendance", "at_inventory", "et_inventory_categories", "at_trip_entry_prices", "at_lodge_allocations", "at_trip_inventory_variants", "at_trip_inventory_selections", "at_inventory_variants", "at_inventory_variant_prices", "at_booking_orders", "at_inventory_quote_lines", "at_reservation_checkout", "at_reservation_payments", "at_inventory_vouchers", "at_inventory_voucher_uses", "at_reservation_refunds", "at_membership_plans", "at_membership_prices", "at_membership_order_people", "at_trip_entry_variants", "at_trip_order_people"}
	sequences := map[string]bool{}
	if grant {
		if _, err := tx.ExecContext(ctx, "REVOKE ALL ON SCHEMA "+namespace+" FROM "+target+"; GRANT USAGE ON SCHEMA "+namespace+" TO "+target); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "REVOKE ALL ON ALL SEQUENCES IN SCHEMA "+namespace+" FROM "+target); err != nil {
			return err
		}
	}
	var use, create bool
	if err := tx.QueryRowContext(ctx, `SELECT has_schema_privilege($1,$2,'USAGE'),has_schema_privilege($1,$2,'CREATE')`, role, schema).Scan(&use, &create); err != nil {
		return err
	}
	if !use || create {
		return fmt.Errorf("unexpected runtime privileges on schema %s", schema)
	}
	for _, table := range tables {
		object := namespace + "." + pq.QuoteIdentifier(table)
		if grant {
			if _, err := tx.ExecContext(ctx, "REVOKE ALL ON "+object+" FROM "+target+"; GRANT "+policy[table]+" ON "+object+" TO "+target); err != nil {
				return err
			}
		}
		owned, err := insertSequences(ctx, tx, object)
		if err != nil {
			return err
		}
		for _, sequence := range owned {
			sequences[sequence] = true
			if grant {
				if _, err := tx.ExecContext(ctx, "GRANT USAGE,SELECT ON SEQUENCE "+sequence+" TO "+target); err != nil {
					return err
				}
			}
		}
	}
	return verifySchemaPrivileges(ctx, tx, role, schema, tables, sequences, policy)
}
