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
	if err := db.Get(&namespace, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	var valid bool
	if err := db.Get(&valid, `SELECT to_regclass($1) IS NOT NULL
		AND to_regnamespace('tm2_' || md5(current_schema())) IS NULL AND to_regclass($2) IS NULL`, namespace+".at_tm2_events", namespace+".age_ranges"); err != nil || !valid {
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

func TestTM2MembershipValidityBounds(t *testing.T) {
	db := testdb.Open(t, "")
	if err := ApplyFresh(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users (name, username, email, membership_validity)
		VALUES ('Synthetic Member', 'synthetic-member', 'synthetic@example.test', '[2026-10-01,2027-10-01)')`); err != nil {
		t.Fatal(err)
	}
	var valid bool
	if err := db.Get(&valid, `SELECT membership_validity @> DATE '2026-10-01'
		AND NOT membership_validity @> DATE '2027-10-01'
		FROM st_users WHERE username = 'synthetic-member'`); err != nil || !valid {
		t.Fatalf("unexpected membership boundary: valid=%t: %v", valid, err)
	}
	for _, invalid := range []string{"empty", "[2026-10-01,)", "[2026-10-01,infinity)"} {
		_, err := db.Exec(`UPDATE st_users SET membership_validity = $1::daterange
			WHERE username = 'synthetic-member'`, invalid)
		if pg, ok := err.(*pq.Error); !ok || pg.Constraint != "st_users_membership_validity_bounds" {
			t.Fatalf("invalid range %q: expected bounds violation, got %v", invalid, err)
		}
	}
}
