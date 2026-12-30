package tm2checkout

import (
	"context"
	"testing"
	"time"

	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/tm2bookings"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/lib/pq"
)

type providerStub struct{ attempts []int64 }

func (p *providerStub) CreateTM2BookingCheckout(_ context.Context, attempt tm2bookings.PaymentAttempt) (string, string, error) {
	p.attempts = append(p.attempts, attempt.ID.Int64)
	return "cs_test_tm2_direct", "https://checkout.example.test/tm2", nil
}

func TestDirectCheckoutRetriesAndSettlesOnce(t *testing.T) {
	db := testdb.Open(t, "")
	ctx := context.Background()
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var namespace string
	if err := db.Get(&namespace, tm2cycles.NamespaceQuery); err != nil {
		t.Fatal(err)
	}
	ns := pq.QuoteIdentifier(namespace)
	if _, err := db.Exec(`
	    INSERT INTO st_users (id,name,username,email) VALUES (11,'Test member','member-test','member@example.test');
	    INSERT INTO ` + ns + `.at_tm2_products (name,state,visibility) VALUES ('Lodge','published','authenticated');
	    INSERT INTO ` + ns + `.at_tm2_stock_pools (product_id,name,stock_unit,quantity) VALUES (1,'Beds','bed_night',30);
	    INSERT INTO ` + ns + `.at_tm2_variants (product_id,stock_pool_id,name,price_minor,currency,charge_unit,stock_code)
	    VALUES (1,1,'Bed',3000,'NZD','night','BED');
	    INSERT INTO ` + ns + `.at_tm2_bookings (owner_user_id,start_date,end_date)
	    VALUES (11,current_date+20,current_date+21);
	    INSERT INTO ` + ns + `.at_tm2_booking_lines (booking_id,product_id,variant_id,stock_pool_id,start_date,end_date,
	        quantity,charge_unit,charged_units,unit_price_minor,currency)
	    VALUES (1,1,1,1,current_date+20,current_date+21,1,'night',1,3000,'NZD');`); err != nil {
		t.Fatal(err)
	}
	provider := &providerStub{}
	service := Service{Store: tm2bookings.Store{DB: db}, Provider: provider}
	invalid, err := service.Start(ctx, 11, 1, 2999, "NZD")
	if err != nil || invalid.State != "quote_changed" || len(provider.attempts) != 0 {
		t.Fatalf("stale quote reached the provider: %+v, %v", invalid, err)
	}
	for range 2 {
		result, err := service.Start(ctx, 11, 1, 3000, "NZD")
		if err != nil || result.State != "checkout" || result.CheckoutURL == "" {
			t.Fatalf("start: %+v, %v", result, err)
		}
	}
	if len(provider.attempts) != 2 || provider.attempts[0] != provider.attempts[1] {
		t.Fatalf("retry used a fresh attempt: %v", provider.attempts)
	}
	for i, amount := range []int64{2999, 3000, 3000} {
		settled, err := service.Store.SettleCheckout(ctx, provider.attempts[0], "cs_test_tm2_direct", amount, "nzd", time.Now())
		if err != nil || settled != (i > 0) {
			t.Fatalf("settlement %d: %t, %v", i, settled, err)
		}
	}
	var confirmed bool
	if err := db.Get(&confirmed, "SELECT state = 'confirmed' AND (SELECT count(*) FROM "+ns+".at_tm2_payments WHERE booking_id = 1)=1 FROM "+ns+".at_tm2_bookings WHERE id = 1"); err != nil || !confirmed {
		t.Fatalf("booking did not settle exactly once: %t, %v", confirmed, err)
	}
}
