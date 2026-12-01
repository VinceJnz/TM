package parallelbooking

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"context"
	"errors"
	"testing"
)

func TestMembershipCoverageRenewalAndStockEligibility(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t, "")
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema, date, end string
	if err := db.QueryRow(`SELECT current_schema(),(today+1)::text,(today+2)::text FROM
 (SELECT (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date today) dates`).Scan(&schema, &date, &end); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email) VALUES
 (100,'Member','member','member@example.test'),(101,'Partner','partner','partner@example.test'),
 (102,'Life member','life','life@example.test')`); err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db, Schema: bookingschema.Name(schema)}
	plan, err := s.PublishMembershipPlan(ctx, MembershipPlan{Name: "Couple annual", Kind: "couple"}, InventoryPrice{EffectiveOn: date})
	if err != nil {
		t.Fatal(err)
	}
	req := MembershipRequest{PlanID: plan.ID, StartsOn: date}
	if _, err := s.QuoteMembership(ctx, 100, req); !errors.Is(err, ErrMembershipCoverage) {
		t.Fatalf("incorrect coverage: %v", err)
	}
	req.People = []int{100, 101}
	first, err := s.QuoteMembership(ctx, 100, req)
	if err != nil || first.Departure == "" || first.ChargingUnit != "annual" {
		t.Fatalf("annual quote=%+v error=%v", first, err)
	}
	duplicate, err := s.QuoteMembership(ctx, 101, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmFreeReservation(ctx, first.ID, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmFreeReservation(ctx, duplicate.ID, 101); !errors.Is(err, ErrMembershipCoverage) {
		t.Fatalf("overlapping coverage: %v", err)
	}
	people, err := s.MembershipOrderPeople(ctx, first.ID, 100)
	if err != nil || len(people) != 2 {
		t.Fatalf("covered people=%v error=%v", people, err)
	}
	if owned, err := s.IsOwnedOrder(ctx, first.ID, 100, false); err != nil || owned {
		t.Fatalf("inventory route could access membership: %v, %v", owned, err)
	}
	renew := req
	renew.StartsOn = first.Departure
	if next, err := s.QuoteMembership(ctx, 100, renew); err != nil || next.Arrival != first.Departure {
		t.Fatalf("renewal=%+v error=%v", next, err)
	}
	life, err := s.PublishMembershipPlan(ctx, MembershipPlan{Name: "Life member", Kind: "life"}, InventoryPrice{EffectiveOn: date})
	if err != nil {
		t.Fatal(err)
	}
	lifetime, err := s.QuoteMembership(ctx, 102, MembershipRequest{PlanID: life.ID, StartsOn: date})
	if err != nil || lifetime.Departure != "" || lifetime.ChargingUnit != "lifetime" {
		t.Fatalf("life quote=%+v error=%v", lifetime, err)
	}
	if err := s.ConfirmFreeReservation(ctx, lifetime.ID, 102); err != nil {
		t.Fatal(err)
	}
	stock, err := s.RegisterInventory(ctx, Inventory{Kind: "equipment", Name: "Member tent", Units: 1})
	if err != nil {
		t.Fatal(err)
	}
	rate, err := s.RegisterInventoryVariant(ctx, stock.ID, InventoryVariant{Name: "Member day rate", ChargingUnit: "day", MemberOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PublishInventoryPrice(ctx, stock.ID, rate.ID, InventoryPrice{EffectiveOn: date}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.QuoteInventory(ctx, 102, ReservationRequest{InventoryID: stock.ID, VariantID: rate.ID, Arrival: date, Departure: end, Units: 1}); err != nil {
		t.Fatalf("life membership did not permit members-only hire: %v", err)
	}
}
