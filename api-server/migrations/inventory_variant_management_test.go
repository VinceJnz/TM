package migrations

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"fmt"
	"testing"

	"github.com/lib/pq"
)

func TestInventoryRateUpgradePreservesLegacySeasonRange(t *testing.T) {
	db := testdb.Open(t, "")
	var schema string
	if err := db.Get(&schema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	ns := pq.QuoteIdentifier(bookingschema.Name(schema))
	_, err := db.Exec(fmt.Sprintf(`
 CREATE TABLE et_seasons(id integer PRIMARY KEY,start_day integer,length integer);
 INSERT INTO et_seasons VALUES (1,335,90);
 CREATE SCHEMA %[1]s;
 CREATE TABLE %[1]s.at_inventory_variants(id integer PRIMARY KEY,inventory_id integer,name text,season_id integer);
 CREATE UNIQUE INDEX ON %[1]s.at_inventory_variants(inventory_id,lower(name));
 INSERT INTO %[1]s.at_inventory_variants VALUES (1,2,'Existing summer',1);
 CREATE TABLE %[1]s.at_inventory_variant_prices(variant_id integer,effective_on date,amount_minor bigint);
 INSERT INTO %[1]s.at_inventory_variant_prices VALUES (1,'2026-01-01',3250);`, ns))
	if err != nil {
		t.Fatal(err)
	}
	migration, err := files.ReadFile("0059_inventory_variant_management.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	var valid bool
	err = db.Get(&valid, fmt.Sprintf(`SELECT published AND season_start_day=335 AND season_length=90 AND amount_minor=3250
 AND %[1]s.inventory_rate_covers('2027-01-01',season_start_day,season_length)
 AND NOT %[1]s.inventory_rate_covers('2027-06-01',season_start_day,season_length)
 FROM %[1]s.at_inventory_variant_prices WHERE variant_id=1`, ns))
	if err != nil || !valid {
		t.Fatalf("migrated published rate did not preserve its date range: %t, %v", valid, err)
	}
	if _, err := db.Exec("DELETE FROM " + ns + ".at_inventory_variant_prices WHERE variant_id=1"); err == nil {
		t.Fatal("published price could be deleted")
	}
}
