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
	if err := store.ConfirmFreeReservation(ctx, first.ID, 101); !errors.Is(err, ErrPaymentRequired) {
		t.Fatalf("paid entry confirmed without payment: %v", err)
	}
	a, err := store.PrepareInventoryCheckout(ctx, first.ID, 101, "hiker@example.test", "https://example.test")
	if err != nil {
		t.Fatal(err)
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
}
