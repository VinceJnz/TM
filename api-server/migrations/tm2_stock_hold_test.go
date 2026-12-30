package migrations

import (
	"context"
	"testing"
	"time"

	"api-server/v2/internal/testdb"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/lib/pq"
)

func TestTM2StockHoldsSerializeSharedCapacity(t *testing.T) {
	db := testdb.Open(t, "")
	if err := ApplyFresh(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.Get(&schema, tm2cycles.NamespaceQuery); err != nil {
		t.Fatal(err)
	}
	ns := pq.QuoteIdentifier(schema)
	if _, err := db.Exec(`
		INSERT INTO st_users (id,name,username,email) VALUES
		    (11,'First member','first-test','first@example.test'), (12,'Second member','second-test','second@example.test');
		INSERT INTO ` + ns + `.at_tm2_products (name,state,visibility) VALUES ('Synthetic lodge','published','authenticated');
		INSERT INTO ` + ns + `.at_tm2_stock_pools (product_id,name,stock_unit,quantity) VALUES (1,'Bed','bed_night',1);
		INSERT INTO ` + ns + `.at_tm2_variants (product_id,stock_pool_id,name,price_minor,currency,charge_unit,stock_code)
		VALUES (1,1,'Adult',6000,'NZD','night','ADULT'),(1,1,'Youth',3000,'NZD','night','YOUTH');
		INSERT INTO ` + ns + `.at_tm2_bookings (owner_user_id,start_date,end_date)
		VALUES (11,'2027-06-04','2027-06-05'), (12,'2027-06-04','2027-06-05'), (11,'2027-06-05','2027-06-06');
		INSERT INTO ` + ns + `.at_tm2_booking_lines (booking_id,product_id,variant_id,stock_pool_id,start_date,end_date,
		    quantity,charge_unit,charged_units,unit_price_minor,currency)
		VALUES
		    (1,1,1,1,'2027-06-04','2027-06-05',1,'night',1,6000,'NZD'),
		    (2,1,2,1,'2027-06-04','2027-06-05',1,'night',1,3000,'NZD'),
		    (3,1,1,1,'2027-06-05','2027-06-06',1,'night',1,6000,'NZD');
		INSERT INTO ` + ns + `.at_tm2_events (name, leader_user_id, committee_group_id, time_zone, starts_at, ends_at,
		    booking_opens_at,booking_closes_at,cancellation_cutoff_at)
		VALUES ('Synthetic event',11,2,'Pacific/Auckland','2027-06-05 12:00+12','2027-06-06 12:00+12',
		    '2027-04-01','2027-06-01','2027-05-29');`); err != nil {
		t.Fatal(err)
	}
	query := "SELECT " + ns + ".claim_booking_stock($1,$2,$3)"
	reserve := "SELECT " + ns + ".reserve_event_product(1,1,ARRAY[1]::bigint[],true)"
	var count int
	if err := db.Get(&count, reserve); err != nil || count != 1 {
		t.Fatalf("reserve neighbouring night: %d %v", count, err)
	}
	var blocked string
	expiry := time.Now().Add(time.Hour)
	if err := db.Get(&blocked, query, 3, 11, expiry); err != nil || blocked != "reserved" {
		t.Fatalf("direct booking on an event night: %q %v", blocked, err)
	}
	if err := db.Get(&blocked, query, 1, 12, expiry); err != nil || blocked != "missing" {
		t.Fatalf("other user's booking: %q %v", blocked, err)
	}
	type result struct {
		state string
		err   error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for i := 1; i <= 2; i++ {
		go func(booking int) {
			<-start
			var state string
			err := db.Get(&state, query, booking, 10+booking, expiry)
			results <- result{state, err}
		}(i)
	}
	close(start)
	observed := map[string]int{}
	for i := 0; i < 2; i++ {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		observed[got.state]++
	}
	if observed["held"] != 1 || observed["capacity"] != 1 {
		t.Fatalf("last bed was not claimed exclusively: %v", observed)
	}
}
