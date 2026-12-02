package migrations

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"testing"

	"github.com/lib/pq"
)

func TestBookingCatalogueUpgradePreservesInventory(t *testing.T) {
	db := testdb.Open(t, "")
	var schema string
	if err := db.Get(&schema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	namespace := pq.QuoteIdentifier(bookingschema.Name(schema))
	if _, err := db.Exec("CREATE SCHEMA " + namespace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE " + namespace + ".at_inventory(id integer PRIMARY KEY, kind text, name text, units integer);" +
		"CREATE TABLE " + namespace + ".at_trip_entry_variants(id integer PRIMARY KEY);" +
		"INSERT INTO " + namespace + ".at_inventory VALUES (7,'lodge','Existing lodge',20),(8,'equipment','Existing tent',2)"); err != nil {
		t.Fatal(err)
	}
	migration, err := files.ReadFile("0057_booking_catalogue_and_trip_rates.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	var preserved int
	if err := db.Get(&preserved, "SELECT count(*) FROM "+namespace+".at_inventory i JOIN "+namespace+
		".et_inventory_categories c ON c.id=i.category_id WHERE NOT i.retired AND i.version=1 AND i.location='' "+
		"AND ((i.id=7 AND i.units=20 AND c.name='Accommodation') OR (i.id=8 AND i.units=2 AND c.name='Equipment'))"); err != nil || preserved != 2 {
		t.Fatalf("preserved inventory rows=%d, error=%v", preserved, err)
	}
	if _, err := db.Exec("UPDATE " + namespace + ".at_inventory SET category_id=2 WHERE id=7"); err == nil {
		t.Fatal("equipment category accepted for nightly accommodation")
	}
}
