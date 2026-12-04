package migrations

import (
	"context"
	"errors"

	"api-server/v2/modelMethods/tm2cycles"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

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
		"; GRANT SELECT, INSERT ON "+table+" TO "+name+
		"; GRANT EXECUTE ON FUNCTION "+schema+".membership_offers(integer,date) TO "+name); err != nil {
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
		AND NOT has_any_column_privilege($1,$3,'UPDATE,REFERENCES')
		AND has_function_privilege($1,$4,'EXECUTE')
		AND NOT has_function_privilege($1,$4,'EXECUTE WITH GRANT OPTION')`,
		role, namespace, pq.QuoteIdentifier(namespace)+".membership_cycles",
		pq.QuoteIdentifier(namespace)+".membership_offers(integer,date)")
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("unexpected effective privileges for TM2 membership cycles")
	}
	return nil
}
