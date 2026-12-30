package handlerTM2Bookings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-server/v2/app/appCore"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/tm2bookings"
	"api-server/v2/modelMethods/tm2cycles"
	"api-server/v2/models"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

func TestDirectBookingChecksEligibilityExclusivityAndOwner(t *testing.T) {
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
	    INSERT INTO st_users (id,name,username,email,user_birth_date,member_status_id,membership_validity)
	    VALUES (11,'Dated member','member-test','member@example.test','1990-01-01',1,daterange(current_date-10,current_date+90,'[)')),
	           (12,'Non-member','guest-test','guest@example.test','1990-01-01',0,NULL);
	    INSERT INTO st_group (id,name) VALUES (22,'Lodge access');
	    INSERT INTO st_user_group (user_id,group_id) VALUES (11,22);
	    INSERT INTO ` + ns + `.at_tm2_products (name,state,visibility) VALUES ('Member lodge','published','restricted');
	    INSERT INTO ` + ns + `.at_tm2_product_groups (product_id,group_id) VALUES (1,22);
	    INSERT INTO ` + ns + `.at_tm2_stock_pools (product_id,name,stock_unit,quantity) VALUES (1,'Beds','bed_night',30);
	    INSERT INTO ` + ns + `.at_tm2_variants (product_id,stock_pool_id,name,price_minor,currency,charge_unit,stock_code)
	    VALUES (1,1,'Member bed',3000,'NZD','night','MEMBER');
	    INSERT INTO ` + ns + `.at_tm2_variant_rates (product_id,variant_id,age_group_id,is_member) VALUES (1,1,1,true);
	    INSERT INTO ` + ns + `.at_tm2_events (name, leader_user_id, committee_group_id, time_zone, starts_at, ends_at,
	        booking_opens_at, booking_closes_at, cancellation_cutoff_at)
	    VALUES ('Event',11,22,'Pacific/Auckland',now()+interval '5 days',now()+interval '7 days',
	        now(),now()+interval '4 days',now()+interval '3 days');
	    SELECT ` + ns + `.reserve_event_product(1,1,ARRAY[1]::bigint[],true);`); err != nil {
		t.Fatal(err)
	}
	var blocked string
	if err := db.Get(&blocked, "SELECT min(use_date)::text FROM "+ns+".at_tm2_event_reserved_dates"); err != nil {
		t.Fatal(err)
	}
	var dates struct {
		Start string `db:"starts"`
		End   string `db:"ends"`
	}
	if err := db.Get(&dates, `SELECT ((statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date + 10)::text AS starts,
		((statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date + 12)::text AS ends`); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	Register(app, router)
	request := func(method, path string, userID int, payload string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(payload))
		if userID > 0 {
			r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: userID, AccessScope: "own"}))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s user %d: expected %d, got %d: %s", method, path, userID, want, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const offers = "/tm2/direct-offers"
	request(http.MethodGet, offers, 0, "", http.StatusUnauthorized)
	hidden := request(http.MethodGet, offers+"?date="+dates.Start, 12, "", http.StatusOK)
	if strings.TrimSpace(string(hidden)) != "[]" {
		t.Fatalf("restricted offer exposed: %s", hidden)
	}
	visible := request(http.MethodGet, offers+"?date="+dates.Start, 11, "", http.StatusOK)
	if !strings.Contains(string(visible), "Member bed") {
		t.Fatalf("qualified offer missing: %s", visible)
	}
	makeDraft := func(start string, price int) string {
		return fmt.Sprintf(`{"variant_id":1,"quantity":2,"price_minor":%d,"currency":"NZD","start_date":%q,"end_date":%q}`,
			price, start, dates.End)
	}
	const create = "/tm2/bookings/direct"
	request(http.MethodPost, create, 11, makeDraft(blocked, 3000), http.StatusConflict)
	request(http.MethodPost, create, 11, makeDraft(dates.Start, 2999), http.StatusConflict)
	var quote tm2bookings.Quote
	body := request(http.MethodPost, create, 11, makeDraft(dates.Start, 3000), http.StatusCreated)
	if err := json.Unmarshal(body, &quote); err != nil || quote.AmountMinor != 12000 || quote.BookingID <= 0 {
		t.Fatalf("unexpected direct quote: %s: %v", body, err)
	}
	other := request(http.MethodGet, "/tm2/bookings", 12, "", http.StatusOK)
	if strings.TrimSpace(string(other)) != "[]" {
		t.Fatalf("another owner's draft was returned: %s", other)
	}
}
