package handlerTM2Questionnaires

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
	"api-server/v2/localHandlers/handlerTM2Events"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/tm2cycles"
	"api-server/v2/modelMethods/tm2questionnaires"
	"api-server/v2/models"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

func TestEventPublicationPinsTM2QuestionnaireRevision(t *testing.T) {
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
		VALUES (10,'Test leader','test-leader','leader@example.test',2,1,daterange(current_date-30,current_date+90,'[)'));
		INSERT INTO ` + ns + `.at_tm2_events (name, location, trip_type_id, leader_user_id, committee_group_id, time_zone, starts_at, ends_at,
		    booking_opens_at, booking_closes_at, cancellation_cutoff_at)
		VALUES ('Synthetic event','Track',1,10,2,'Pacific/Auckland', now()+interval '10 days',now()+interval '12 days',
		    NULL,now()+interval '9 days',now()+interval '3 days');
		INSERT INTO ` + ns + `.at_tm2_products (name,state,visibility) VALUES ('Lodge','published','authenticated');
		INSERT INTO ` + ns + `.at_tm2_stock_pools (product_id,name,stock_unit,quantity) VALUES (1,'Beds','bed_night',30);
		INSERT INTO ` + ns + `.at_tm2_variants (product_id,stock_pool_id,name,price_minor,currency,charge_unit,stock_code)
		VALUES (1,1,'Member bed',3000,'NZD','night','MEMBER');`); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	Register(app, router)
	handlerTM2Events.Register(app, router)
	request := func(method, path, scope, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if scope != "" {
			r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: 10, AccessScope: scope}))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const library = "/tm2/questionnaires"
	const first = `{"name":"Participant details","version":0,
	    "questions":[{"key":"allergies","label":"Any allergies?","type":"yes_no","required":true}]}`
	request(http.MethodPost, library, "own", first, http.StatusForbidden)
	body := request(http.MethodPost, library, "any", first, http.StatusOK)
	var revision tm2questionnaires.Published
	if err := json.Unmarshal(body, &revision); err != nil || revision.ID <= 0 || revision.Version != 1 {
		t.Fatalf("invalid publication: %s: %v", body, err)
	}
	publish := fmt.Sprintf(`{"questionnaire_revision_id":%d,"version":1}`, revision.ID)
	const event = "/tm2/events/admin/1"
	request(http.MethodPost, event+"/publish", "any", publish, http.StatusUnprocessableEntity)
	request(http.MethodPost, event+"/products", "any", `{"product_id":1,"variant_ids":[1]}`, http.StatusCreated)
	request(http.MethodPost, event+"/publish", "any", publish, http.StatusConflict)
	publish = fmt.Sprintf(`{"questionnaire_revision_id":%d,"version":2}`, revision.ID)
	request(http.MethodPost, event+"/publish", "any", publish, http.StatusNoContent)
	var opened bool
	if err := db.Get(&opened, "SELECT booking_opens_at <= statement_timestamp() FROM "+ns+".at_tm2_events WHERE id=1"); err != nil || !opened {
		t.Fatalf("booking did not open at publication: %v", err)
	}
	request(http.MethodPost, event+"/publish", "any", publish, http.StatusConflict)
	item := fmt.Sprintf("%s/%d", library, revision.QuestionnaireID)
	request(http.MethodPut, item, "any", first, http.StatusConflict)
	second := strings.Replace(strings.Replace(first, `"version":0`, `"version":1`, 1), "Any allergies?", "Food allergies?", 1)
	request(http.MethodPut, item, "any", second, http.StatusOK)
	request(http.MethodDelete, item, "any", "", http.StatusNoContent)
	var old models.Questionnaire
	oldBody := request(http.MethodGet, fmt.Sprintf("%s/revisions/%d", library, revision.ID), "any", "", http.StatusOK)
	if err := json.Unmarshal(oldBody, &old); err != nil || len(old.Questions) != 1 || old.Questions[0].Label != "Any allergies?" {
		t.Fatalf("published revision changed: %s: %v", oldBody, err)
	}
	var pinned int64
	if err := db.Get(&pinned, "SELECT questionnaire_revision_id FROM "+ns+".at_tm2_events WHERE id = 1"); err != nil || pinned != revision.ID {
		t.Fatalf("event no longer pins the original revision: %d: %v", pinned, err)
	}
}
