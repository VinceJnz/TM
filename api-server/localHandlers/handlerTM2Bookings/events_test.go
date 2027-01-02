package handlerTM2Bookings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api-server/v2/app/appCore"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/tm2bookings"
	"api-server/v2/modelMethods/tm2cycles"
	"api-server/v2/models"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

func TestEventBookingAppliesEventEligibilityAndParticipantDates(t *testing.T) {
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
	    INSERT INTO st_users (id,name,username,email,user_birth_date,user_account_status_id,member_status_id,membership_validity,user_account_hidden)
	    VALUES (11,'Future member','event-member','member@example.test','1990-01-01',2,1,
	               daterange((now() AT TIME ZONE 'Pacific/Auckland')::date+10,(now() AT TIME ZONE 'Pacific/Auckland')::date+60,'[)'),false),
	           (12,'Hidden profile','event-hidden','hidden@example.test','1990-01-01',2,0,NULL,true);
	    INSERT INTO st_group (id,name) VALUES (30,'Event committee');
	    INSERT INTO __test__.at_tm2_products (name,state,visibility) VALUES ('Event beds','published','authenticated');
	    INSERT INTO __test__.at_tm2_stock_pools (product_id,name,stock_unit,quantity) VALUES (1,'Beds','bed_night',30);
	    INSERT INTO __test__.at_tm2_variants (product_id,stock_pool_id,name,price_minor,currency,charge_unit,stock_code)
	    VALUES (1,1,'Member bed',3000,'NZD','night','EVENT-MEMBER'),
	           (1,1,'Guest bed',2000,'NZD','night','EVENT-GUEST');
	    INSERT INTO __test__.at_tm2_variant_rates (product_id,variant_id,age_group_id,is_member)
	    SELECT 1,1,id,true FROM et_user_age_groups WHERE lower(age_group)='adult';
	    INSERT INTO __test__.at_tm2_variant_rates (product_id,variant_id,age_group_id,is_member)
	    SELECT 1,2,id,false FROM et_user_age_groups WHERE lower(age_group)='youth';
	    INSERT INTO __test__.at_tm2_events (name,location,trip_type_id,leader_user_id,committee_group_id,time_zone,starts_at,ends_at,
	        booking_opens_at,booking_closes_at,cancellation_cutoff_at)
	    SELECT 'Event','Hut',1,11,30,'Pacific/Auckland',
	        (local_day+10+time '16:00') AT TIME ZONE 'Pacific/Auckland',
	        (local_day+12+time '11:00') AT TIME ZONE 'Pacific/Auckland',
	        now()-interval '1 day',now()+interval '6 days',now()+interval '3 days'
	    FROM (SELECT (now() AT TIME ZONE 'Pacific/Auckland')::date AS local_day) AS dates;
	    SELECT __test__.reserve_event_product(1,1,ARRAY[1,2]::bigint[],true);
	    SELECT __test__.publish_questionnaire(0,0,'Event questions',
	        '[{"key":"emergency_contact","label":"Emergency contact","type":"text","required":true}]',11);
	    SELECT __test__.publish_event(1,1,version) FROM __test__.at_tm2_events WHERE id=1;
	`, "__test__", ns)
	if _, err := db.Exec(fixture); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	Register(app, router)
	RegisterEvents(app, router)
	request := func(method, path string, owner int, input any, want int) string {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(string(body)))
		if owner > 0 {
			r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: owner, AccessScope: "own"}))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s for %d: got %d, want %d: %s", method, path, owner, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	const event = "/tm2/events/1"
	request(http.MethodGet, "/tm2/events", 0, nil, http.StatusUnauthorized)
	if search := request(http.MethodGet, "/tm2/booking-participants?q=Hidden", 11, nil, http.StatusOK); strings.TrimSpace(search) != "[]" {
		t.Fatalf("hidden account returned to another requester: %s", search)
	}
	var form tm2bookings.EventForm
	if err := json.Unmarshal([]byte(request(http.MethodGet, event+"/booking-form", 11, nil, http.StatusOK)), &form); err != nil {
		t.Fatal(err)
	}
	first, err := time.Parse(time.DateOnly, form.StartsOn)
	if err != nil {
		t.Fatal(err)
	}
	ageAtEvent := first.AddDate(-12, 0, 0).Format(time.DateOnly)
	oneNight := first.AddDate(0, 0, 1).Format(time.DateOnly)
	memberID := int32(11)
	member := tm2bookings.EventPerson{AccountID: &memberID}
	guest := tm2bookings.EventPerson{DisplayName: "Youth guest", BirthDate: &ageAtEvent}
	for _, example := range []struct {
		person tm2bookings.EventPerson
		want   string
	}{{member, "Member bed"}, {guest, "Guest bed"}} {
		var offers []tm2bookings.EventOffer
		raw := request(http.MethodPost, event+"/participant-offers", 11, example.person, http.StatusOK)
		if err := json.Unmarshal([]byte(raw), &offers); err != nil || len(offers) != 1 || offers[0].VariantName != example.want {
			t.Fatalf("expected %s, got %s: %v", example.want, raw, err)
		}
	}
	memberPrice, guestPrice := int64(3000), int64(2000)
	answers := func(name string) map[string]json.RawMessage {
		return map[string]json.RawMessage{"emergency_contact": json.RawMessage(fmt.Sprintf("%q", name))}
	}
	draft := tm2bookings.EventDraft{QuestionnaireRevisionID: form.QuestionnaireRevisionID, People: []tm2bookings.EventParticipant{
		{EventPerson: member, StartDate: oneNight, EndDate: form.EndsOn, Choices: []tm2bookings.EventChoice{{VariantID: 1, PriceMinor: &memberPrice}}},
		{EventPerson: guest, StartDate: form.StartsOn, EndDate: form.EndsOn, Choices: []tm2bookings.EventChoice{{VariantID: 2, PriceMinor: &guestPrice}}, Answers: answers("Guest contact")},
	}}
	request(http.MethodPost, event+"/bookings", 11, draft, http.StatusUnprocessableEntity)
	draft.People[0].Answers = answers("Member contact")
	draft.People[1].Choices[0] = draft.People[0].Choices[0]
	request(http.MethodPost, event+"/bookings", 11, draft, http.StatusUnprocessableEntity)
	draft.People[1].Choices[0] = tm2bookings.EventChoice{VariantID: 2, PriceMinor: &guestPrice}
	var quote tm2bookings.Quote
	raw := request(http.MethodPost, event+"/bookings", 11, draft, http.StatusCreated)
	if err := json.Unmarshal([]byte(raw), &quote); err != nil || quote.AmountMinor != 7000 {
		t.Fatalf("expected one member night plus two guest nights, got %s: %v", raw, err)
	}
	list := request(http.MethodGet, "/tm2/bookings", 11, nil, http.StatusOK)
	if strings.Contains(list, "Member contact") || strings.Contains(list, "Guest contact") {
		t.Fatalf("private answers exposed in booking list: %s", list)
	}
	other := request(http.MethodGet, "/tm2/bookings", 12, nil, http.StatusOK)
	if strings.TrimSpace(other) != "[]" {
		t.Fatalf("another owner's event booking was exposed: %s", other)
	}
	if _, err := db.Exec("UPDATE at_tm2_events SET capacity=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO st_user_group(user_id,group_id) VALUES(12,30)"); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := db.Get(&version, "SELECT version FROM at_tm2_events WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	reply := func(actor int, action string, ver int, want string) {
		t.Helper()
		var got string
		if err := db.Get(&got, "SELECT respond_to_trip(1,$1,$2,1,$3,'Changed meeting place')", actor, ver, action); err != nil || got != want {
			t.Fatalf("reply %s expected %s got %s: %v", action, want, got, err)
		}
	}
	reply(12, "notify", version, "missing")
	reply(11, "notify", version, "ok")
	reply(11, "notify", version, "stale")
	reply(12, "withdraw", version+2, "missing")
	reply(11, "withdraw", version+2, "ok")
	var pending int
	if err := db.Get(&pending, "SELECT jsonb_array_length(withdrawals) FROM trip_updates_for(11) WHERE id=1"); err != nil || pending != 1 {
		t.Fatalf("missing withdrawal request: %d %v", pending, err)
	}
	if err := db.Get(&pending, "SELECT count(*) FROM trip_updates_for(9999)"); err != nil || pending != 0 {
		t.Fatalf("exposed trip update: %d %v", pending, err)
	}
	var status string
	if err := db.Get(&status, "SELECT result FROM "+ns+".prepare_booking_checkout($1,11,7000,'NZD',now())", quote.BookingID); err != nil || status != "capacity" {
		t.Fatalf("expected headcount limit: %s %v", status, err)
	}
	if err := db.Get(&status, "SELECT result FROM plan_event('cancel',1,(SELECT version FROM at_tm2_events WHERE id=1),'{}')"); err != nil || status != "booked" {
		t.Fatalf("expected linked booking protection: %s %v", status, err)
	}
	if _, err := db.Exec("UPDATE at_tm2_events SET capacity=NULL WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE st_users SET membership_validity=NULL WHERE id=11"); err != nil {
		t.Fatal(err)
	}
	var result string
	if err := db.Get(&result, "SELECT result FROM "+ns+".prepare_booking_checkout($1,11,7000,'NZD',now())", quote.BookingID); err != nil || result != "quote_changed" {
		t.Fatalf("checkout did not recheck event eligibility: %s: %v", result, err)
	}
}
