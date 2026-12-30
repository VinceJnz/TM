package handlerTM2Bookings

import (
	"context"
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

func TestParticipantCancellationRefundsAndCommitteeExceptions(t *testing.T) {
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
	    INSERT INTO st_users (id,name,username,email,user_account_status_id)
	    VALUES (11,'Booking owner','cancel-owner','owner@example.test',2),
	           (12,'Committee member','cancel-committee','committee@example.test',2),
	           (13,'Other administrator','cancel-admin','admin@example.test',2);
	    INSERT INTO st_group (id,name) VALUES (30,'Event committee');
	    INSERT INTO st_user_group (user_id,group_id) VALUES (12,30);
	    SELECT __test__.publish_questionnaire(0,0,'Event questions','[]',11);
	    INSERT INTO __test__.at_tm2_events (name,leader_user_id,committee_group_id,time_zone,starts_at,ends_at,
	        booking_opens_at,booking_closes_at,cancellation_cutoff_at,cancellation_penalty_bps,state,questionnaire_revision_id)
	    SELECT event_name,11,30,'Pacific/Auckland',event_start,event_start+interval '2 days',
	        event_start-interval '14 days',event_start-interval '1 hour',event_start-interval '7 days',2500,'published',1
	    FROM (VALUES ('Early',now()+interval '10 days'),('Late',now()+interval '2 days'),
	        ('Started',now()-interval '1 hour')) AS dates(event_name,event_start);
	    INSERT INTO __test__.at_tm2_bookings (owner_user_id,event_id,questionnaire_revision_id,start_date,end_date,
	        state,cancellation_cutoff_at,cancellation_penalty_bps)
	    SELECT 11,id,1,starts_at::date,ends_at::date,'confirmed',cancellation_cutoff_at,cancellation_penalty_bps
	    FROM __test__.at_tm2_events ORDER BY id;
	    INSERT INTO __test__.at_tm2_participants (booking_id,display_name)
	    VALUES (1,'Early participant'),(2,'Late participant'),(3,'Started participant'),(3,'Other participant');
	    INSERT INTO __test__.at_tm2_products (name,state,visibility) VALUES ('Beds','published','authenticated');
	    INSERT INTO __test__.at_tm2_stock_pools (product_id,name,stock_unit,quantity) VALUES (1,'Beds','bed_night',30);
	    INSERT INTO __test__.at_tm2_variants (product_id,stock_pool_id,name,price_minor,currency,charge_unit,stock_code)
	    VALUES (1,1,'Bed',1001,'NZD','night','CANCEL-BED');
	    INSERT INTO __test__.at_tm2_booking_lines (booking_id,participant_id,product_id,variant_id,stock_pool_id,start_date,end_date,
	        quantity,charge_unit,charged_units,unit_price_minor,currency)
	    SELECT person.booking_id,person.id,1,1,1,booking.start_date,booking.start_date+1,1,'night',1,1001,'NZD'
	    FROM __test__.at_tm2_participants AS person JOIN __test__.at_tm2_bookings AS booking ON booking.id=person.booking_id;
	    INSERT INTO __test__.at_tm2_payments (booking_id,provider,provider_reference,amount_minor,currency)
	    VALUES (1,'stripe','cs_early',1001,'NZD'),(2,'stripe','cs_late',1001,'NZD'),(3,'stripe','cs_started',2002,'NZD');
	`, "__test__", ns)
	if _, err := db.Exec(fixture); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	RegisterCancellations(app, router)
	request := func(method, path string, owner int, payload string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(payload))
		r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: owner, AccessScope: "any"}))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s for %d: got %d, want %d: %s", method, path, owner, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	cancel := func(booking, participant, actor, penalty, want int) {
		t.Helper()
		request(http.MethodPost, fmt.Sprintf("/tm2/bookings/%d/participants/%d/cancel", booking, participant), actor,
			fmt.Sprintf(`{"expected_penalty_minor":%d}`, penalty), want)
	}
	cancel(3, 3, 13, 1001, http.StatusNotFound)
	cancel(3, 2, 11, 1001, http.StatusNotFound)
	cancel(2, 2, 11, 0, http.StatusConflict)
	cancel(1, 1, 11, 0, http.StatusNoContent)
	cancel(2, 2, 11, 250, http.StatusNoContent)
	cancel(3, 3, 11, 1001, http.StatusNoContent)
	cancel(3, 3, 11, 1001, http.StatusNoContent)
	var state string
	if err := db.Get(&state, "SELECT state FROM "+ns+".at_tm2_bookings WHERE id=3"); err != nil || state != "confirmed" {
		t.Fatalf("a partial cancellation changed the remaining booking: %s: %v", state, err)
	}
	var refunds int
	if err := db.Get(&refunds, "SELECT count(*) FROM "+ns+".at_tm2_refunds"); err != nil || refunds != 2 {
		t.Fatalf("full-fee cancellation must not queue a refund, got %d: %v", refunds, err)
	}
	request(http.MethodGet, "/tm2/bookings/3/participants", 13, "", http.StatusNotFound)
	const exception = "/tm2/bookings/3/participants/3/exception"
	const agreed = `{"expected_penalty_minor":1001,"agreed_penalty_minor":300,"reason":"Synthetic committee agreement"}`
	request(http.MethodPost, exception, 13, agreed, http.StatusNotFound)
	request(http.MethodPost, exception, 12, agreed, http.StatusNoContent)
	request(http.MethodPost, exception, 12, agreed, http.StatusNoContent)
	if details := request(http.MethodGet, "/tm2/bookings/3/participants", 11, "", http.StatusOK); !strings.Contains(details, `"refund_minor":701`) {
		t.Fatalf("approved refund missing from the participant detail: %s", details)
	}
	if list := request(http.MethodGet, "/tm2/cancellation-exceptions", 12, "", http.StatusOK); !strings.Contains(list, `"exception_applied":true`) {
		t.Fatalf("exception missing from committee view: %s", list)
	}
	if list := request(http.MethodGet, "/tm2/cancellation-exceptions", 13, "", http.StatusOK); strings.TrimSpace(list) != "[]" {
		t.Fatalf("committee records were exposed: %s", list)
	}
	store := tm2bookings.Store{DB: db}
	for _, expected := range []struct {
		session string
		amount  int64
	}{{"cs_early", 1001}, {"cs_late", 751}, {"cs_started", 701}} {
		refund, err := store.ClaimRefund(ctx)
		if err != nil || refund.SessionID != expected.session || refund.AmountMinor != expected.amount || refund.Key == "" {
			t.Fatalf("expected refund %s/%d, got %s/%d: %v", expected.session, expected.amount, refund.SessionID, refund.AmountMinor, err)
		}
		if saved, err := store.RecordRefund(ctx, refund.ID, fmt.Sprintf("re_test_%d", refund.ID), "succeeded"); err != nil || !saved {
			t.Fatalf("could not record provider refund: %t: %v", saved, err)
		}
	}
}
