package tm2checkout

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"api-server/v2/app/services/checkout"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/tm2bookings"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/lib/pq"
)

type recoverProvider struct {
	result *checkout.Session
	err    error
}

func (p recoverProvider) LookupTM2Checkout(context.Context, tm2bookings.RecoveryAttempt) (*checkout.Session, error) {
	return p.result, p.err
}

func TestRecoverySettlesPaidCheckoutAndReleasesOnlyVerifiedAbsentSessions(t *testing.T) {
	db := testdb.Open(t, "")
	ctx := context.Background()
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.Get(&schema, tm2cycles.NamespaceQuery); err != nil {
		t.Fatal(err)
	}
	ns := pq.QuoteIdentifier(schema)
	fixture := strings.ReplaceAll(`
	    INSERT INTO st_users (id,name,username,email,user_birth_date)
	    VALUES (11,'Test account','recovery-member','member@example.test','1990-01-01');
	    INSERT INTO __test__.at_tm2_products (name,state,visibility) VALUES ('Membership','published','authenticated');
	    INSERT INTO __test__.at_tm2_variants (product_id,name,price_minor,currency,charge_unit,stock_code)
	    VALUES (1,'Annual',5000,'NZD','membership_term','RECOVERY');
	    INSERT INTO __test__.at_tm2_membership_cycles (starts_on,ends_on) VALUES (current_date-30,current_date+335);
	    INSERT INTO st_users (id,name,username,email) VALUES (12,'Reviewer','reviewer','reviewer@example.test');
	    INSERT INTO at_tm2_membership_applications(user_id,cycle_id,status,version,decided_by,decided_at)
	    VALUES (11,1,'approved',2,12,now());
	    INSERT INTO __test__.at_tm2_membership_purchases (user_id,cycle_id,variant_id,product_name,variant_name,
	        valid_dates,full_price_minor,amount_minor,currency,accepted_at,expires_at,next_recovery_at)
	    VALUES (11,1,1,'Membership','Annual',daterange(current_date,current_date+335,'[)'),
	        5000,4500,'NZD',now()-interval '60 minutes',now()-interval '10 minutes',now()-interval '5 minutes');
	    INSERT INTO __test__.at_tm2_bookings (owner_user_id,start_date,end_date,state,hold_expires_at)
	    VALUES (11,current_date+1,current_date+2,'held',now()-interval '10 minutes'),
	           (11,current_date+1,current_date+2,'held',now()+interval '5 minutes');
	    INSERT INTO __test__.at_tm2_booking_payment_attempts
	        (booking_id,owner_id,checkout_email,amount_minor,currency,started_at,expires_at,next_recovery_at)
	    VALUES (1,11,'',3000,'NZD',now()-interval '55 minutes',now()-interval '10 minutes',now()-interval '5 minutes'),
	           (2,11,'',3000,'NZD',now()-interval '40 minutes',now()+interval '5 minutes',now()-interval '4 minutes');
	`, "__test__", ns)
	if _, err := db.Exec(fixture); err != nil {
		t.Fatal(err)
	}
	store := tm2bookings.Store{DB: db}
	now := time.Now()
	membership, err := store.ClaimCheckoutRecovery(ctx, true)
	if err != nil || !membership.Membership {
		t.Fatalf("membership not claimed: %+v: %v", membership, err)
	}
	paid := &checkout.Session{ID: "cs_recovered_membership", State: "complete",
		Paid: true, PaidAt: membership.StartedAt.Add(time.Minute), Currency: "nzd", Amount: membership.AmountMinor}
	for range 2 {
		if err := recoverCheckout(ctx, store, recoverProvider{result: paid}, membership, now); err != nil {
			t.Fatal(err)
		}
	}
	var termCount int
	if err := db.Get(&termCount, "SELECT count(*) FROM "+ns+".at_tm2_membership_terms WHERE purchase_id=$1", membership.ID); err != nil || termCount != 1 {
		t.Fatalf("expected one reconciled paid term, got %d: %v", termCount, err)
	}
	old, err := store.ClaimCheckoutRecovery(ctx, false)
	if err != nil || old.ID != 1 {
		t.Fatalf("overdue booking attempt not claimed: %+v: %v", old, err)
	}
	recent, err := store.ClaimCheckoutRecovery(ctx, false)
	if err != nil || recent.ID != 2 {
		t.Fatalf("active booking attempt not claimed: %+v: %v", recent, err)
	}
	if err := recoverCheckout(ctx, store, recoverProvider{err: errors.New("synthetic Stripe outage")}, old, now); err == nil {
		t.Fatal("provider failure was treated as definitive absence")
	}
	assertState := func(id int, want string) {
		t.Helper()
		var state string
		if err := db.Get(&state, "SELECT state FROM "+ns+".at_tm2_bookings WHERE id=$1", id); err != nil || state != want {
			t.Fatalf("booking %d: wanted %s, got %s: %v", id, want, state, err)
		}
	}
	assertState(1, "held")
	if err := recoverCheckout(ctx, store, recoverProvider{}, recent, now); err != nil {
		t.Fatal(err)
	}
	assertState(2, "held")
	if err := recoverCheckout(ctx, store, recoverProvider{}, old, now); err != nil {
		t.Fatal(err)
	}
	assertState(1, "draft")
}
