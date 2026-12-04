package migrations

import (
	"api-server/v2/internal/testdb"
	"context"
	"github.com/lib/pq"
	"strings"
	"testing"
)

func TestLatestMatchesLastEmbeddedMigration(t *testing.T) {
	names := Names()
	if len(names) == 0 || names[len(names)-1] != Latest {
		t.Fatalf("schema compatibility expects %q, embedded migrations are %v", Latest, names)
	}
}

func TestRuntimeSchemaCompatibility(t *testing.T) {
	db := testdb.Open(t, "")
	ctx := context.Background()
	if err := Apply(ctx, db, false); err != nil {
		t.Fatal(err)
	}
	const future = "9999_future.sql"
	if _, err := db.Exec(`INSERT INTO schema_migrations(version,checksum,compatible_since) VALUES($1,$2,$3)`, future, strings.Repeat("a", 64), Latest); err != nil {
		t.Fatal(err)
	}
	if err := Check(ctx, db); err != nil {
		t.Fatalf("compatible expansion rejected: %v", err)
	}
	if err := Apply(ctx, db, false); err == nil {
		t.Fatal("old migration runner accepted unknown migration")
	}
	if _, err := db.Exec(`UPDATE schema_migrations SET compatible_since=NULL WHERE version=$1`, future); err != nil {
		t.Fatal(err)
	}
	if err := Check(ctx, db); err == nil {
		t.Fatal("undeclared future migration accepted")
	}
	if _, err := db.Exec(`UPDATE schema_migrations SET compatible_since=$2 WHERE version=$1`, future, Latest); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE version=$1`, Latest); err != nil {
		t.Fatal(err)
	}
	if err := Check(ctx, db); err == nil {
		t.Fatal("future migration masked a missing required migration")
	}
}

func TestRetiredMigrationsRemainValidHistory(t *testing.T) {
	db := testdb.Open(t, "")
	ctx := context.Background()
	if err := ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var oldSchemaExists bool
	if err := db.Get(&oldSchemaExists, `SELECT to_regnamespace('booking_v2_' || md5(current_schema())) IS NOT NULL`); err != nil || oldSchemaExists {
		t.Fatalf("fresh install created a retired schema: %t, %v", oldSchemaExists, err)
	}
	for version, checksum := range retiredMigrationChecksums {
		if _, err := db.Exec(`INSERT INTO schema_migrations(version,checksum) VALUES($1,$2)`, version, checksum); err != nil {
			t.Fatal(err)
		}
	}
	if err := Apply(ctx, db, false); err != nil {
		t.Fatalf("known retired history blocked migrations: %v", err)
	}
	if err := Check(ctx, db); err != nil {
		t.Fatalf("known retired history blocked readiness: %v", err)
	}
	if _, err := db.Exec(`UPDATE schema_migrations SET checksum=$1 WHERE version=$2`, strings.Repeat("0", 64), "0061_trip_inventory_items.sql"); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, db, false); err == nil {
		t.Fatal("migrations accepted altered retired history")
	}
	if err := Check(ctx, db); err == nil {
		t.Fatal("readiness accepted altered retired history")
	}
}

func TestEmptyDatabaseBootstrapAndRepeat(t *testing.T) {
	db := testdb.Open(t, "")
	ctx := context.Background()
	if err := Apply(ctx, db, false); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, db, false); err != nil {
		t.Fatal("repeat migration failed:", err)
	}
	if err := Check(ctx, db); err != nil {
		t.Fatal(err)
	}
	var users, versions int
	if err := db.Get(&users, "SELECT count(*) FROM st_users"); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&versions, "SELECT count(*) FROM schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if users != 0 || versions != len(Names()) {
		t.Fatal("bootstrap copied user data or omitted migration history")
	}
	var profileGrants int
	if err := db.Get(&profileGrants, `
		SELECT count(*) FROM st_group_resource gr
		JOIN et_resource r ON r.id = gr.resource_id
		JOIN et_access_scope s ON s.id = gr.access_scope_id
		JOIN et_access_level a ON a.id = gr.access_level_id
		WHERE r.name = 'myProfile' AND s.name = 'own' AND a.name IN ('GET', 'PUT')
	`); err != nil || profileGrants != 6 {
		t.Fatalf("expected own-profile GET and PUT grants for the three default groups, got %d: %v", profileGrants, err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email) VALUES(1,'Synthetic','synthetic','synthetic@example.test');
INSERT INTO at_trips(id,owner_id,trip_name,trip_status_id,trip_type_id) VALUES(1,1,'Synthetic trip',1,1);
INSERT INTO at_bookings(id,owner_id,trip_id,booking_status_id) VALUES(1,1,1,1);
INSERT INTO at_payments(booking_id,payment_date,amount) VALUES(1,CURRENT_DATE,10);`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM at_bookings WHERE id=1"); err == nil {
		t.Fatal("financial history was deletable")
	}
	if _, err := db.Exec("UPDATE schema_migrations SET checksum='changed' WHERE version=$1", Latest); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, db, false); err == nil {
		t.Fatal("checksum mismatch accepted")
	}
}

func TestExistingDatabaseRequiresExplicitAdoption(t *testing.T) {
	db := testdb.Open(t, "CREATE TABLE existing_data(id integer)")
	if err := Apply(context.Background(), db, false); err == nil {
		t.Fatal("existing database silently baselined")
	}
	if err := Apply(context.Background(), db, true); err == nil {
		t.Fatal("incompatible schema adopted")
	}
}

func TestAuditedAdoptionAndRestrictedRole(t *testing.T) {
	baseline, err := files.ReadFile("0001_baseline.sql")
	if err != nil {
		t.Fatal(err)
	}
	db := testdb.Open(t, string(baseline))
	ctx := context.Background()
	if err := Apply(ctx, db, false); err == nil {
		t.Fatal("implicit adoption accepted")
	}
	if err := Apply(ctx, db, true); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.Get(&schema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	role := schema + "_api"
	if _, err := db.Exec("CREATE ROLE " + pq.QuoteIdentifier(role)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DROP OWNED BY " + pq.QuoteIdentifier(role))
		db.Exec("DROP ROLE " + pq.QuoteIdentifier(role))
	})
	if err := GrantRuntimeAccess(ctx, db, role); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SET LOCAL ROLE " + pq.QuoteIdentifier(role)); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.Get(&count, "SELECT count(*) FROM st_users"); err != nil {
		t.Fatal("runtime reads unavailable:", err)
	}
	if _, err := tx.Exec("DELETE FROM schema_migrations"); err == nil {
		t.Fatal("runtime role can rewrite migration history")
	}
}
