package parallelbooking

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"context"
	"errors"
	"testing"
	"time"
)

func TestTripEntryHoldsCapacityAndConfirmsAfterPayment(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t, "")
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema, date string
	if err := db.QueryRow(`SELECT current_schema(),((CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date+1)::text`).Scan(&schema, &date); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email) VALUES
 (100,'Leader','leader','leader@example.test'),(101,'Hiker','hiker','hiker@example.test'),(102,'Other','other','other@example.test')`); err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db, Schema: bookingschema.Name(schema)}
	count := 1
	trip, err := store.Publish(ctx, "Paid hike", date, date, "Bring boots", 100, &count, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Confirm(ctx, trip, 101, true); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("free confirmation bypassed paid entry: %v", err)
	}
	variant, err := store.PublishTripEntry(ctx, trip, 100, false, TripEntryVariant{Name: "Standard", AmountMinor: 1000})
	if err != nil {
		t.Fatal(err)
	}
	req := TripEntryRequest{VariantID: variant.ID, Acknowledged: true}
	first, err := store.QuoteTripEntry(ctx, trip, 101, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.QuoteTripEntry(ctx, trip, 102, req)
	if err != nil {
		t.Fatal(err)
	}
	rate := InventoryPrice{EffectiveOn: date, AmountMinor: 4000}
	if err := store.PublishTripPrice(ctx, trip, variant.ID, 102, false, rate); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("other organiser changed the rate: %v", err)
	}
	if err := store.PublishTripPrice(ctx, trip, variant.ID, 100, false, rate); err != nil {
		t.Fatal(err)
	}
	if choices, err := store.TripEntryVariants(ctx, trip); err != nil || len(choices) != 1 || choices[0].AmountMinor != 1000 {
		t.Fatalf("future rate should not apply today: %v, %v", choices, err)
	}
	rate = InventoryPrice{EffectiveOn: "2021-01-01", AmountMinor: 2500}
	if err := store.PublishTripPrice(ctx, trip, variant.ID, 100, false, rate); err != nil {
		t.Fatal(err)
	}
	if err := store.PublishTripPrice(ctx, trip, variant.ID, 100, false, rate); !errors.Is(err, ErrPriceExists) {
		t.Fatalf("duplicate rate date was accepted: %v", err)
	}
	if updated, err := store.QuoteTripEntry(ctx, trip, 102, req); err != nil || updated.TotalMinor != 2500 {
		t.Fatalf("new quotes should use the revised rate: %+v, %v", updated, err)
	}
	if err := store.ConfirmFreeReservation(ctx, first.ID, 101); !errors.Is(err, ErrPaymentRequired) {
		t.Fatalf("paid entry confirmed without payment: %v", err)
	}
	a, err := store.PrepareInventoryCheckout(ctx, first.ID, 101, "hiker@example.test", "https://example.test")
	if err != nil {
		t.Fatal(err)
	}
	open, err := store.OpenOrderCheckouts(ctx)
	if err != nil || len(open) != 1 || open[0].ReservationID != first.ID || open[0].AmountMinor != 1000 {
		t.Fatalf("open payment queue: %v, %v", open, err)
	}
	if _, err := store.PrepareInventoryCheckout(ctx, second.ID, 102, "other@example.test", "https://example.test"); !errors.Is(err, ErrTripFull) {
		t.Fatalf("payment hold did not consume capacity: %v", err)
	}
	if names, err := store.Roster(ctx, trip, 100, false); err != nil || len(names) != 0 {
		t.Fatalf("unpaid attendee on roster: %v, %v", names, err)
	}
	if err := store.RecordInventoryPayment(ctx, a.ID, "cs_paid_trip", "evt_paid_trip", "nzd", 1000, time.Now()); err != nil {
		t.Fatal(err)
	}
	if names, err := store.Roster(ctx, trip, 100, false); err != nil || len(names) != 1 || names[0] != "Hiker" {
		t.Fatalf("paid roster: %v, %v", names, err)
	}
	approvalTrip, err := store.PublishTrip(ctx, "Approval hike", date, date, "Bring boots", 100, &count, true, TripEntryPolicy{LeaderApproval: true})
	if err != nil {
		t.Fatal(err)
	}
	choices, err := store.TripEntryVariants(ctx, approvalTrip)
	if err != nil || len(choices) != 1 || choices[0].AmountMinor != 0 {
		t.Fatalf("free approval options: %v, %v", choices, err)
	}
	waiting, err := store.QuoteTripEntry(ctx, approvalTrip, 101, TripEntryRequest{VariantID: choices[0].ID, Acknowledged: true})
	if err != nil || waiting.Status != "awaiting_approval" {
		t.Fatalf("pending approval=%+v error=%v", waiting, err)
	}
	if err := store.ConfirmFreeReservation(ctx, waiting.ID, 101); !errors.Is(err, ErrReservationClosed) {
		t.Fatalf("confirmation bypassed leader approval: %v", err)
	}
	if _, err := store.TripApprovals(ctx, approvalTrip, 102, false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unassigned member read approvals: %v", err)
	}
	approvals, err := store.TripApprovals(ctx, approvalTrip, 100, false)
	if err != nil || len(approvals) != 1 || approvals[0].Participants != "Hiker" {
		t.Fatalf("leader approvals: %v, %v", approvals, err)
	}
	if err := store.ReviewTripApproval(ctx, approvalTrip, waiting.ID, 102, false, true); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unassigned reviewer approved request: %v", err)
	}
	if err := store.ReviewTripApproval(ctx, approvalTrip, waiting.ID, 100, false, true); err != nil {
		t.Fatal(err)
	}
	if names, err := store.Roster(ctx, approvalTrip, 100, false); err != nil || len(names) != 1 || names[0] != "Hiker" {
		t.Fatalf("approved roster: %v, %v", names, err)
	}
}
