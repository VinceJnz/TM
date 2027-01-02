package handlerTM2Events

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
	"api-server/v2/modelMethods/tm2cycles"
	"api-server/v2/modelMethods/tm2events"
	"api-server/v2/models"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

func TestEventAdminDraftAndProductReservation(t *testing.T) {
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
	    INSERT INTO st_users (id,name,username,email,user_account_status_id,member_status_id,membership_validity)
	    VALUES (10,'Active Leader','test-active','active@example.test',2,1,'[2026-01-01,2027-01-01)'),
	           (11,'Expired Leader','test-expired','expired@example.test',2,1,'[2025-01-01,2026-01-01)');
	    INSERT INTO st_group (name) VALUES ('Test Committee');
	    INSERT INTO ` + ns + `.at_tm2_products (name,state) VALUES ('Lodge','published');
	    INSERT INTO ` + ns + `.at_tm2_stock_pools (product_id,name,stock_unit,quantity) VALUES (1,'Beds','bed_night',30);
	    INSERT INTO ` + ns + `.at_tm2_variants (product_id,stock_pool_id,name,price_minor,currency,charge_unit,stock_code)
	    VALUES (1,1,'Member bed',3000,'NZD','night','MEMBER');`); err != nil {
		t.Fatal(err)
	}
	var committee int
	if err := db.Get(&committee, "SELECT id FROM st_group WHERE name = 'Test Committee'"); err != nil {
		t.Fatal(err)
	}
	role := namespace + "_runtime"
	quotedRole := pq.QuoteIdentifier(role)
	if _, err := db.Exec("CREATE ROLE " + quotedRole); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("RESET ROLE; DROP OWNED BY " + quotedRole + "; DROP ROLE " + quotedRole); err != nil {
			t.Error(err)
		}
	})
	if err := migrations.GrantRuntimeAccess(ctx, db, role); err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("SET ROLE " + quotedRole); err != nil {
		t.Fatal(err)
	}
	if err := migrations.CheckRuntimeRole(ctx, db); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	Register(app, router)
	request := func(method, path, scope, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if scope != "" {
			r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: 10, AccessScope: scope}))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s (%s): got %d, want %d: %s", method, path, scope, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	draft := func(leader int, zone string) string {
		return fmt.Sprintf(`{"name":"Test event","location":"Lodge","trip_type_id":1,"leader_user_id":%d,"committee_group_id":%d,"time_zone":%q,
		    "starts_at":"2026-12-04T12:00:00+13:00","ends_at":"2026-12-06T12:00:00+13:00",
		    "booking_opens_at":"2026-10-01T09:00:00+13:00","booking_closes_at":"2026-12-01T09:00:00+13:00",
		    "cancellation_cutoff_at":"2026-11-27T12:00:00+13:00"}`, leader, committee, zone)
	}
	const path = "/tm2/events/admin"
	request(http.MethodGet, path, "", "", http.StatusUnauthorized)
	request(http.MethodPost, path, "own", draft(10, "Pacific/Auckland"), http.StatusForbidden)
	request(http.MethodGet, path+"/choices", "own", "", http.StatusForbidden)
	request(http.MethodPost, path, "any", draft(11, "Pacific/Auckland"), http.StatusUnprocessableEntity)
	request(http.MethodPost, path, "any", draft(10, "Invalid/Zone"), http.StatusUnprocessableEntity)
	choices := request(http.MethodGet, path+"/choices", "any", "", http.StatusOK)
	if !strings.Contains(string(choices), "Lodge") {
		t.Fatalf("published dated products missing from choices: %s", choices)
	}
	const policyPath = path + "/booking-policy"
	const update = `{"open_days":30,"close_days":3,"cutoff_days":7,"version":1,"cancellation_penalty_bps":1235}`
	if !strings.Contains(string(choices), `"open_days":null`) || !strings.Contains(string(choices), `"close_days":5`) || !strings.Contains(string(choices), `"cancellation_penalty_bps":0`) {
		t.Fatal("unexpected booking defaults")
	}
	request("POST", policyPath, "own", update, 403)
	for _, invalid := range []string{"-1", "10001"} {
		request("POST", policyPath, "any", strings.Replace(update, "1235", invalid, 1), 422)
	}
	request("POST", policyPath, "any", `{"version":1,"open_days":3,"close_days":4,"cutoff_days":0}`, 422)
	request("POST", policyPath, "any", `{"version":1,"close_days":4,"cutoff_days":0}`, 422)
	request("POST", policyPath, "any", `{"open_days":null,"close_days":4,"cutoff_days":0}`, 409)
	request("POST", policyPath, "any", update, 204)
	request("POST", policyPath, "any", update, 409)
	if !strings.Contains(string(request("GET", path+"/choices", "any", "", 200)), `"open_days":30`) {
		t.Fatal("policy was not updated")
	}
	request("POST", policyPath, "any", `{"version":2,"open_days":null,"close_days":5,"cutoff_days":5}`, 204)
	if !strings.Contains(string(request("GET", path+"/choices", "any", "", 200)), `"cancellation_penalty_bps":1235`) {
		t.Fatal("a date-only policy change must preserve the penalty")
	}
	created := request(http.MethodPost, path, "any",
		strings.ReplaceAll(draft(10, "Pacific/Auckland"), ":00+13:00", ""), http.StatusCreated)
	var event struct{ ID int64 }
	if err := json.Unmarshal(created, &event); err != nil || event.ID <= 0 {
		t.Fatalf("draft creation returned %s: %v", created, err)
	}
	var events []tm2events.Event
	list := request(http.MethodGet, path+"?limit=1", "any", "", http.StatusOK)
	if err := json.Unmarshal(list, &events); err != nil || len(events) != 1 ||
		events[0].State != "draft" || events[0].ResponseRetentionMonths != 6 ||
		events[0].CancellationPenaltyBPS == nil || *events[0].CancellationPenaltyBPS != 1235 ||
		events[0].StartsAt.UTC().Format("2006-01-02T15:04") != "2026-12-03T23:00" {
		t.Fatalf("expected one draft with six months' retention, got %s: %v", list, err)
	}
	products := fmt.Sprintf("%s/%d/products", path, event.ID)
	const product = `{"product_id":1,"variant_ids":[1]}`
	request(http.MethodPost, products, "own", product, http.StatusForbidden)
	request(http.MethodPost, products, "any", `{"product_id":1,"variant_ids":[1,1]}`, http.StatusUnprocessableEntity)
	result := request(http.MethodPost, products, "any", product, http.StatusCreated)
	if strings.TrimSpace(string(result)) != `{"reserved_dates":2}` {
		t.Fatalf("wanted two reserved nights, got %s", result)
	}
	request(http.MethodPost, products, "any", product, http.StatusConflict)
	assigned := request(http.MethodGet, products, "any", "", http.StatusOK)
	if !strings.Contains(string(assigned), `"reserved_dates":2`) {
		t.Fatalf("missing assigned product: %s", assigned)
	}
	// The planning committee can hold the slot without a named leader.
	request("POST", policyPath, "any", `{"version":3,"open_days":null,"close_days":5,"cutoff_days":5,"cancellation_penalty_bps":10000}`, 204)
	planning := strings.Replace(draft(10, "Pacific/Auckland"), `"leader_user_id":10`, fmt.Sprintf(`"planning_group_id":%d,"capacity":15`, committee), 1)
	planning = strings.ReplaceAll(planning, "Test event", "Committee weekend")
	invalid := strings.ReplaceAll(planning, "2026-12-06", "2026-10-01")
	preview := fmt.Sprintf(`{"rows":[%s,%s,%s]}`, planning, planning, invalid)
	request("POST", path+"/batch", "", preview, 401)
	request("POST", path+"/batch", "own", preview, 403)
	check := func(raw []byte, want ...string) {
		t.Helper()
		var rows []tm2events.PlanResult
		if json.Unmarshal(raw, &rows) != nil || len(rows) != len(want) {
			t.Fatal(string(raw))
		}
		for i, w := range want {
			if rows[i].Status != w {
				t.Fatal(string(raw))
			}
		}
	}
	check(request("POST", path+"/batch", "any", preview, 200), "ready", "duplicate", "invalid_event_time")
	commit := strings.Replace(preview, `{"rows"`, `{"commit":true,"rows"`, 1)
	check(request("POST", path+"/batch", "any", commit, 200), "created", "duplicate", "invalid_event_time")
	check(request("POST", path+"/batch", "any", commit, 200), "duplicate", "duplicate", "invalid_event_time")
	request("POST", path+"/2/publish", "any", `{"version":1,"questionnaire_revision_id":1}`, 422)
	edit := func(d string, version int) string { return fmt.Sprintf(`{"version":%d,`, version) + d[1:] }
	request("POST", path+"/2/edit", "own", edit(planning, 1), 403)
	request("POST", path+"/2/edit", "any", planning, 409)
	overlap := strings.ReplaceAll(draft(10, "Pacific/Auckland"), "Test event", "Other trip")
	request("POST", path+"/2/edit", "any", edit(overlap, 1), 409)
	later := strings.NewReplacer("2026-12-04", "2026-12-11", "2026-12-06", "2026-12-13").Replace(overlap)
	request("POST", path+"/2/edit", "any", edit(later, 1), 204)
	request("POST", path+"/2/edit", "any", edit(later, 1), 409)
	request("POST", path+"/2/products", "any", product, 201)
	// A failed move keeps the old nights and version intact.
	conflict := strings.NewReplacer("2026-12-04", "2026-12-11", "2026-12-06", "2026-12-13", "Committee weekend", "Move").Replace(planning)
	raw := request("POST", path+"/1/edit", "any", edit(conflict, 2), 409)
	if !strings.Contains(string(raw), "event_stock") {
		t.Fatalf("expected reservation conflict: %s", raw)
	}
	request("POST", path+"/2/cancel", "own", `{"version":2}`, 403)
	request("POST", path+"/2/cancel", "any", `{"version":1}`, 409)
	request("POST", path+"/2/cancel", "any", `{"version":3}`, 204)
	request("POST", path+"/1/edit", "any", edit(conflict, 2), 204)
	check(request("POST", path+"/batch", "any", preview, 200), "duplicate", "duplicate", "invalid_event_time")
	if err := json.Unmarshal(request("GET", path, "any", "", 200), &events); err != nil || len(events) != 2 || events[0].Version != 3 ||
		events[0].LeaderID != nil || events[1].State != "cancelled" || events[1].LeaderID == nil {
		t.Fatalf("unexpected independent trips: %+v %v", events, err)
	}
	future := strings.ReplaceAll(planning, "2026-", "2090-")
	future = strings.Replace(future, `"booking_opens_at":"2090-10-01T09:00:00+13:00"`, `"booking_opens_at":null`, 1)
	request("POST", path, "any", future, 201)
	if !strings.Contains(string(request("GET", path, "any", "", 200)), `"booking_opens_at":null`) {
		t.Fatal("expected opening at publication")
	}
	request("POST", path+"/3/advertise", "own", `{"version":1}`, 403)
	request("POST", path+"/3/advertise", "any", `{"version":1}`, 204)
	request("GET", "/tm2/trip-notices", "", "", 401)
	if _, err := db.Exec("UPDATE st_users SET membership_validity='[2090-01-01,2091-01-01)' WHERE id=10"); err != nil {
		t.Fatal(err)
	}
	request("POST", "/tm2/trip-notices/3/volunteer", "own", `{"interested":true,"user_id":11}`, 204)
	if raw := request("GET", "/tm2/trip-notices", "own", "", 200); !strings.Contains(string(raw), `"interested":true`) || strings.Contains(string(raw), "Active Leader") {
		t.Fatal(string(raw))
	}
	request("GET", path+"/3/volunteers", "own", "", 403)
	if raw := request("GET", path+"/3/volunteers", "any", "", 200); !strings.Contains(string(raw), "Active Leader") {
		t.Fatal(string(raw))
	}
	request("POST", path+"/3/unlist", "any", `{"version":2}`, 204)
	if raw := request("GET", "/tm2/trip-notices", "own", "", 200); strings.TrimSpace(string(raw)) != "[]" {
		t.Fatal(string(raw))
	}
	incomplete := strings.Replace(future, `"location":"Lodge",`, "", 1)
	request("POST", path+"/3/edit", "any", edit(incomplete, 3), 204)
	request("POST", path+"/3/advertise", "any", `{"version":4}`, 422)
	incomplete = strings.Replace(future, `"trip_type_id":1,`, "", 1)
	request("POST", path+"/3/edit", "any", edit(incomplete, 4), 204)
	request("POST", path+"/3/advertise", "any", `{"version":5}`, 422)
	checkPenalties := func(last int) {
		t.Helper()
		if err := json.Unmarshal(request("GET", path, "any", "", 200), &events); err != nil || len(events) != 3 {
			t.Fatal("missing trips", err)
		}
		for i, expected := range []int{1235, 10000, last} {
			if events[i].CancellationPenaltyBPS == nil || *events[i].CancellationPenaltyBPS != expected {
				t.Fatalf("trip %d: expected %d basis points", events[i].ID, expected)
			}
		}
	}
	checkPenalties(10000)
	request("POST", path+"/3/edit", "any", strings.Replace(edit(future, 5), "{", `{"cancellation_penalty_bps":0,`, 1), 204)
	checkPenalties(0)
}

func TestPlanningRouteCapabilitiesAndSessions(t *testing.T) {
	router := mux.NewRouter()
	Register(appCore.New(false), router)
	for _, tc := range []struct{ method, path, resource string }{
		{"POST", "events/admin/booking-policy", "tm2Events"},
		{"POST", "events/admin/batch", "tm2Events"},
		{"POST", "events/admin/2/edit", "tm2Events"},
		{"POST", "events/admin/2/cancel", "tm2Events"},
		{"POST", "events/admin/2/advertise", "tm2Events"},
		{"POST", "events/admin/2/unlist", "tm2Events"},
		{"GET", "events/admin/2/volunteers", "tm2Events"},
		{"GET", "trip-notices", "tm2Bookings"},
		{"POST", "trip-notices/2/volunteer", "tm2Bookings"},
		{"GET", "trip-updates", "tm2Bookings"},
		{"GET", "trip-updates/leading", "tm2Bookings"},
		{"POST", "trip-updates/2", "tm2Bookings"},
	} {
		t.Run(tc.method+"-"+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/tm2/"+tc.path, nil)
			var match mux.RouteMatch
			if !router.Match(req, &match) || match.Route.GetName() != "capability:"+tc.resource {
				t.Fatal("wrong route capability")
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("missing session returned %d", w.Code)
			}
		})
	}
}
