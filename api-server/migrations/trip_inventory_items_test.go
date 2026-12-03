package migrations

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"fmt"
	"testing"

	"github.com/lib/pq"
)

func TestTripInventoryUpgradeGroupsExistingOffersByItem(t *testing.T) {
	db := testdb.Open(t, "")
	var schema string
	if err := db.Get(&schema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	ns := pq.QuoteIdentifier(bookingschema.Name(schema))
	_, err := db.Exec(fmt.Sprintf(`
 CREATE SCHEMA %[1]s;
 CREATE TABLE %[1]s.at_trips(id integer PRIMARY KEY);
 CREATE TABLE %[1]s.at_inventory(id integer PRIMARY KEY);
 CREATE TABLE %[1]s.at_inventory_variants(id integer PRIMARY KEY,inventory_id integer);
 CREATE TABLE %[1]s.at_trip_inventory_variants(trip_id integer,variant_id integer,allocation_id integer);
 INSERT INTO %[1]s.at_trips VALUES (1),(2);
 INSERT INTO %[1]s.at_inventory VALUES (3),(4);
 INSERT INTO %[1]s.at_inventory_variants VALUES (51,3),(52,3),(53,4);
 INSERT INTO %[1]s.at_trip_inventory_variants VALUES (1,51,6),(1,52,6),(2,51,NULL);`, ns))
	if err != nil {
		t.Fatal(err)
	}
	migration, err := files.ReadFile("0061_trip_inventory_items.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	var valid bool
	err = db.Get(&valid, fmt.Sprintf(`SELECT (SELECT count(*)=2 AND bool_and(inventory_id=3) FROM %[1]s.at_trip_inventory)
 AND (SELECT count(*)=3 AND max(allocation_id)=6 FROM %[1]s.at_trip_inventory_variants)`, ns))
	if err != nil || !valid {
		t.Fatalf("existing variant offers were not grouped and preserved: %t, %v", valid, err)
	}
}
