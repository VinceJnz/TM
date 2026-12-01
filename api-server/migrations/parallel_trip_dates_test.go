package migrations

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"testing"

	"github.com/lib/pq"
)

func TestParallelTripDatesPreserveAttendance(t *testing.T) {
	db := testdb.Open(t, "CREATE TABLE st_users(id integer PRIMARY KEY); INSERT INTO st_users VALUES (1)")
	var schema string
	if err := db.Get(&schema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	namespace := pq.QuoteIdentifier(bookingschema.Name(schema))
	if _, err := db.Exec("CREATE SCHEMA " + namespace + "; CREATE TABLE " + namespace + ".trips(id integer PRIMARY KEY, trip_date date NOT NULL); CREATE TABLE " + namespace + ".attendance(trip_id integer REFERENCES " + namespace + ".trips(id), user_id integer REFERENCES st_users(id)); INSERT INTO " + namespace + ".trips VALUES (7, '2026-12-01'); INSERT INTO " + namespace + ".attendance VALUES (7, 1)"); err != nil {
		t.Fatal(err)
	}
	migration, err := files.ReadFile("0044_parallel_trip_dates.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	var preserved bool
	if err := db.Get(&preserved, "SELECT EXISTS (SELECT FROM "+namespace+".at_trips t JOIN "+namespace+".at_trip_attendance a ON a.trip_id=t.id WHERE t.id=7 AND a.user_id=1 AND start_date='2026-12-01' AND end_date=start_date)"); err != nil || !preserved {
		t.Fatalf("legacy day trip and attendance preserved=%t, error=%v", preserved, err)
	}
	if _, err := db.Exec("UPDATE " + namespace + ".at_trips SET end_date=start_date-1"); err == nil {
		t.Fatal("expected the trip date range constraint to reject an end before the start")
	}
}
