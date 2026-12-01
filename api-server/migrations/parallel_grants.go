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
	policy := map[string]string{"at_trips": "SELECT,INSERT", "at_trip_attendance": "SELECT,INSERT,DELETE", "at_inventory": "SELECT,INSERT", "at_lodge_allocations": "SELECT,INSERT", "at_inventory_variants": "SELECT,INSERT", "at_inventory_variant_prices": "SELECT,INSERT", "at_inventory_reservations": "SELECT,INSERT,UPDATE (status)", "at_inventory_quote_lines": "SELECT,INSERT"}
	tables := []string{"at_trips", "at_trip_attendance", "at_inventory", "at_lodge_allocations", "at_inventory_variants", "at_inventory_variant_prices", "at_inventory_reservations", "at_inventory_quote_lines"}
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
