package inventorycheckout

import (
	"api-server/v2/app/services/checkout"
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/parallelbooking"
	"api-server/v2/modelMethods/paymentLedger"
	"context"
	"testing"
)

type fakeProvider struct {
	session checkout.Session
	creates int
}

func (f *fakeProvider) Create(_ context.Context, a paymentLedger.Attempt) (checkout.Session, error) {
	f.creates++
	f.session = checkout.Session{ID: "cs_test", URL: "https://example.test/checkout", AttemptID: a.ID, Amount: a.Amount, Currency: "nzd", Mode: "payment", State: "open"}
	return f.session, nil
}

func (f *fakeProvider) Lookup(context.Context, paymentLedger.Attempt) ([]checkout.Session, error) {
	return []checkout.Session{f.session}, nil
}

func TestInventoryCheckoutReusesSessionAndReleasesExpiredStock(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t, "")
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema, arrival, departure string
	if err := db.QueryRow(`SELECT current_schema(),(today+1)::text,(today+2)::text FROM
 (SELECT (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date today) dates`).Scan(&schema, &arrival, &departure); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email) VALUES(101,'Hirer','hirer','hirer@example.test')`); err != nil {
		t.Fatal(err)
	}
	store := parallelbooking.Store{DB: db, Schema: bookingschema.Name(schema)}
	stock, err := store.RegisterInventory(ctx, parallelbooking.Inventory{Kind: "equipment", Name: "Tent", Units: 1})
	if err != nil {
		t.Fatal(err)
	}
	rate, err := store.RegisterInventoryVariant(ctx, stock.ID, parallelbooking.InventoryVariant{Name: "Day", ChargingUnit: "day"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PublishInventoryPrice(ctx, stock.ID, rate.ID, parallelbooking.InventoryPrice{EffectiveOn: arrival, AmountMinor: 1500}); err != nil {
		t.Fatal(err)
	}
	req := parallelbooking.ReservationRequest{InventoryID: stock.ID, VariantID: rate.ID, Arrival: arrival, Departure: departure, Units: 1}
	item, err := store.QuoteInventory(ctx, 101, req)
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeProvider{}
	service := Service{Store: store, Provider: provider}
	for i := 0; i < 2; i++ {
		url, err := service.Start(ctx, item.ID, 101, "hirer@example.test", "https://example.test/#/bookingv2reservations")
		if err != nil || url != "https://example.test/checkout" {
			t.Fatalf("checkout url=%q error=%v", url, err)
		}
	}
	if provider.creates != 1 {
		t.Fatalf("created %d sessions", provider.creates)
	}
	if _, err := store.QuoteInventory(ctx, 101, req); err != parallelbooking.ErrReservationCapacity {
		t.Fatalf("checkout did not hold stock: %v", err)
	}
	provider.session.State = "expired"
	if state, err := service.Reconcile(ctx, item.ID, 101); err != nil || state != "expired" {
		t.Fatalf("reconcile state=%q error=%v", state, err)
	}
	if _, err := store.QuoteInventory(ctx, 101, req); err != nil {
		t.Fatalf("expired checkout did not release stock: %v", err)
	}
}
