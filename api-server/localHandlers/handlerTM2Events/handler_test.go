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
		return fmt.Sprintf(`{"name":"Test event","leader_user_id":%d,"committee_group_id":%d,"time_zone":%q,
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
}
