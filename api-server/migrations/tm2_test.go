package migrations

import (
	"api-server/v2/internal/testdb"
	"context"
	"testing"

	"github.com/lib/pq"
)

func TestTM2AgeRangesAndNamespace(t *testing.T) {
	db := testdb.Open(t, "")
	if err := ApplyFresh(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	var namespace string
	if err := db.Get(&namespace, "SELECT 'tm2_' || md5(current_schema())"); err != nil {
		t.Fatal(err)
	}
	var valid bool
	if err := db.Get(&valid, `SELECT to_regclass($1) IS NOT NULL
		AND to_regclass($2) IS NULL`, namespace+".events", namespace+".age_ranges"); err != nil || !valid {
		t.Fatalf("unexpected TM2 schema: valid=%t: %v", valid, err)
	}
	var boundary string
	if err := db.Get(&boundary, `SELECT age_group FROM et_user_age_groups WHERE age @> 65`); err != nil || boundary != "senior" {
		t.Fatalf("expected age 65 to match senior, got %q: %v", boundary, err)
	}
	if _, err := db.Exec(`UPDATE et_user_age_groups SET age = '[17,19)' WHERE age_group = 'youth'`); err == nil {
		t.Fatal("overlapping age range was accepted")
	} else if pg, ok := err.(*pq.Error); !ok || pg.Code != "23P01" {
		t.Fatalf("unexpected overlap error: %v", err)
	}
}
