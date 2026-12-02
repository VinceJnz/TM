package parallelbooking

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"context"
	"errors"
	"testing"
)

func TestTripPublicationPreservesExistingOrders(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t, "")
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema, date, nextDate string
	if err := db.QueryRow(`SELECT current_schema(),(`+nzToday+`+1)::text,(`+nzToday+`+2)::text`).Scan(&schema, &date, &nextDate); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email) VALUES
 (100,'Leader','leader','leader@example.test'),(101,'Member','member','member@example.test'),(102,'Other','other','other@example.test')`); err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db, Schema: bookingschema.Name(schema)}
	details := TripDetails{Title: "Draft outing", Date: date, EndDate: date, PaidEntry: true}
	id, err := store.CreateTrip(ctx, 100, details, false)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.OrganiserTrips(ctx, 100, false)
	if err != nil || len(rows) != 1 || rows[0].Published || rows[0].Version != 1 {
		t.Fatalf("draft rows: %+v, %v", rows, err)
	}
	if err := store.SetTripPublication(ctx, id, 100, 1, false, true); !errors.Is(err, ErrTripEntryRate) {
		t.Fatalf("published a trip without a rate: %v", err)
	}
	var price int64 = 1750
	details.InitialPrice = &price
	details.Title = "Corrected outing"
	if err := store.EditTrip(ctx, id, 102, 1, false, details); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("other organiser edited a draft: %v", err)
	}
	if err := store.EditTrip(ctx, id, 100, 1, false, details); err != nil {
		t.Fatal(err)
	}
	if err := store.SetTripPublication(ctx, id, 100, 1, false, true); !errors.Is(err, ErrStaleTrip) {
		t.Fatalf("stale publication succeeded: %v", err)
	}
	if err := store.SetTripPublication(ctx, id, 100, 2, false, true); err != nil {
		t.Fatal(err)
	}
	visible, err := store.List(ctx, 101)
	if err != nil || len(visible) != 1 || visible[0].Title != details.Title {
		t.Fatalf("published trip: %+v, %v", visible, err)
	}
	variants, err := store.MemberTripEntryVariants(ctx, id)
	if err != nil || len(variants) != 1 || variants[0].AmountMinor != price {
		t.Fatalf("initial price: %+v, %v", variants, err)
	}
	request := TripEntryRequest{VariantID: variants[0].ID}
	order, err := store.QuoteTripEntry(ctx, id, 101, request)
	if err != nil || order.TotalMinor != price {
		t.Fatalf("quoted price: %+v, %v", order, err)
	}
	details.InitialPrice = nil
	details.EndDate = nextDate
	if err := store.EditTrip(ctx, id, 100, 3, false, details); !errors.Is(err, ErrTripDates) {
		t.Fatalf("moved trip with existing order: %v", err)
	}
	details.EndDate = date
	details.PaidEntry = false
	if err := store.EditTrip(ctx, id, 100, 3, false, details); !errors.Is(err, ErrTripRules) {
		t.Fatalf("changed booking rules with existing order: %v", err)
	}
	if err := store.SetTripPublication(ctx, id, 100, 3, false, false); err != nil {
		t.Fatal(err)
	}
	if visible, err := store.List(ctx, 102); err != nil || len(visible) != 0 {
		t.Fatalf("unpublished trip visible to new member: %+v, %v", visible, err)
	}
	if choices, err := store.MemberTripEntryVariants(ctx, id); err != nil || len(choices) != 0 {
		t.Fatalf("unpublished trip entry options visible: %+v, %v", choices, err)
	}
	if _, err := store.QuoteTripEntry(ctx, id, 102, request); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unpublished trip accepted new quote: %v", err)
	}
	attempt, err := store.PrepareInventoryCheckout(ctx, order.ID, 101, "member@example.test", "https://example.test")
	if err != nil || attempt.BookingID != order.ID || attempt.Amount != price {
		t.Fatalf("original quote not payable: %+v, %v", attempt, err)
	}
	if err := store.SetTripPublication(ctx, id, 100, 4, false, true); err != nil {
		t.Fatal(err)
	}
	if _, err := store.QuoteTripEntry(ctx, id, 102, request); err != nil {
		t.Fatalf("republished trip unavailable: %v", err)
	}
}
