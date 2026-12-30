package migrations

import (
	"testing"

	"api-server/v2/internal/testdb"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

func schemaBefore(t *testing.T, cutover string) *sqlx.DB {
	t.Helper()
	db := testdb.Open(t, `CREATE TABLE schema_migrations(version text PRIMARY KEY, checksum text NOT NULL,
        applied_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP);`+freshBaseline)
	for _, name := range Names() {
		if name <= freshBaselineThrough || name >= cutover {
			continue
		}
		ddl, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(ddl)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return db
}

func TestConsolidatePopulatedSchema(t *testing.T) {
	const cutover = "0083_single_application_schema.sql"
	db := schemaBefore(t, cutover)
	var src string
	if err := db.Get(&src, "SELECT 'tm2_'||md5(current_schema())"); err != nil {
		t.Fatal(err)
	}
	ns := pq.QuoteIdentifier(src)
	if _, err := db.Exec("INSERT INTO " + ns + ".products(name) VALUES ('Synthetic'); " +
		"INSERT INTO " + ns + ".stock_pools(product_id,name,stock_unit,quantity) VALUES (1,'Beds','bed_night',3); " +
		"CREATE TABLE at_tm2_stock_pools(id integer)"); err != nil {
		t.Fatal(err)
	}

	ddl, err := files.ReadFile(cutover)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err == nil {
		t.Fatal("migration overwrote an existing object")
	}
	var name string
	if err := db.Get(&name, "SELECT name FROM "+ns+".products WHERE id=1"); err != nil || name != "Synthetic" {
		t.Fatalf("failed migration did not roll back: %v", err)
	}
	if _, err := db.Exec("DROP TABLE at_tm2_stock_pools"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := db.Get(&ok, `SELECT to_regnamespace($1) IS NULL AND EXISTS (
        SELECT FROM at_tm2_products p JOIN at_tm2_stock_pools s ON s.product_id=p.id
        WHERE p.name='Synthetic' AND s.quantity=3)
        AND NOT EXISTS (SELECT FROM pg_proc WHERE pronamespace=current_schema()::regnamespace
        AND strpos(prosrc,$1||'.')>0)`, src); err != nil || !ok {
		t.Fatalf("incomplete migration: %v", err)
	}
	var id int
	if err := db.Get(&id, "INSERT INTO at_tm2_products(name) VALUES ('Second') RETURNING id"); err != nil || id != 2 {
		t.Fatalf("identity sequence did not follow table: %d %v", id, err)
	}
	if _, err := db.Exec("UPDATE at_tm2_stock_pools SET product_id=999"); err == nil {
		t.Fatal("foreign key missing after schema move")
	}
}
