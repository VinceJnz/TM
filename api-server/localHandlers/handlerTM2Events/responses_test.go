package handlerTM2Events

import (
	"context"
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

func TestResponsesFollowLeaderCommitteeAndDisputeRetention(t *testing.T) {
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
	    VALUES (11,'Event leader','response-leader','leader@example.test',2),
	           (12,'Committee member','response-committee','committee@example.test',2),
	           (13,'Other administrator','response-admin','admin@example.test',2);
	    INSERT INTO st_group (id,name) VALUES (30,'Event committee');
	    INSERT INTO st_user_group (user_id,group_id) VALUES (12,30);
	    SELECT __test__.publish_questionnaire(0,0,'Event questions',
	        '[{"key":"emergency","label":"Emergency contact","type":"text","required":true}]',11);
	    INSERT INTO __test__.at_tm2_events (name,leader_user_id,committee_group_id,time_zone,starts_at,ends_at,
	        booking_opens_at,booking_closes_at,cancellation_cutoff_at,state,questionnaire_revision_id)
	    SELECT event_name,11,30,'Pacific/Auckland',event_end-interval '2 days',event_end,
	        event_end-interval '15 days',event_end-interval '3 days',event_end-interval '7 days','published',1
	    FROM (VALUES ('Current event',now()+interval '1 day'),('Recent event',now()-interval '1 day'),
	        ('Expired event',now()-interval '7 months')) AS dates(event_name,event_end);
	    INSERT INTO __test__.at_tm2_bookings (owner_user_id,event_id,questionnaire_revision_id,start_date,end_date,
	        state,cancellation_cutoff_at,cancellation_penalty_bps)
	    SELECT 13,id,1,starts_at::date,ends_at::date,'confirmed',cancellation_cutoff_at,0
	    FROM __test__.at_tm2_events ORDER BY id;
	    INSERT INTO __test__.at_tm2_participants (booking_id,display_name)
	    SELECT id,'Synthetic participant' FROM __test__.at_tm2_bookings ORDER BY id;
	    INSERT INTO __test__.at_tm2_participant_answers (participant_id,booking_id,questionnaire_revision_id,answers)
	    SELECT id,booking_id,1,'{"emergency":"Synthetic private answer"}' FROM __test__.at_tm2_participants;
	`, "__test__", ns)
	if _, err := db.Exec(fixture); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	RegisterResponses(app, router)
	request := func(method, path string, user int, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: user, AccessScope: "any"}))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s for %d: got %d, want %d: %s", method, path, user, w.Code, want, w.Body.String())
		}
		return w
	}
	const path = "/tm2/event-responses"
	list := request(http.MethodGet, path, 12, "", http.StatusOK).Body.String()
	if !strings.Contains(list, "Recent event") || strings.Contains(list, "Current event") || strings.Contains(list, "Expired event") {
		t.Fatalf("unexpected committee event list: %s", list)
	}
	for _, denied := range []struct {
		event string
		user  int
	}{{"/1", 12}, {"/1", 13}, {"/2", 11}, {"/2", 13}, {"/3", 12}} {
		request(http.MethodGet, path+denied.event, denied.user, "", http.StatusNotFound)
	}
	for _, permitted := range []struct {
		event string
		user  int
	}{{"/1", 11}, {"/2", 12}} {
		result := request(http.MethodGet, path+permitted.event, permitted.user, "", http.StatusOK)
		if !strings.Contains(result.Body.String(), "Synthetic private answer") || result.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected an uncached response for %d: %s", permitted.user, result.Body.String())
		}
	}
	request(http.MethodPut, path+"/2/dispute", 13, `{"open":true}`, http.StatusNotFound)
	request(http.MethodPut, path+"/2/dispute", 12, `{"open":true}`, http.StatusNoContent)
	if _, err := db.Exec("UPDATE " + ns + ".at_tm2_events SET response_retention_months=1, ends_at=now()-interval '7 months', " +
		"starts_at=now()-interval '7 months 2 days', booking_opens_at=now()-interval '7 months 15 days', " +
		"booking_closes_at=now()-interval '7 months 3 days', cancellation_cutoff_at=now()-interval '7 months 7 days' WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	store := tm2events.Store{DB: db}
	if deleted, err := store.PurgeExpiredResponses(ctx, 25); err != nil || deleted != 1 {
		t.Fatalf("expected the expired answer only, deleted %d: %v", deleted, err)
	}
	request(http.MethodGet, path+"/2", 12, "", http.StatusOK)
	request(http.MethodPut, path+"/2/dispute", 12, `{"open":false}`, http.StatusNoContent)
	request(http.MethodGet, path+"/2", 12, "", http.StatusNotFound)
	if deleted, err := store.PurgeExpiredResponses(ctx, 25); err != nil || deleted != 1 {
		t.Fatalf("expected the former dispute answer to expire, deleted %d: %v", deleted, err)
	}
	for table, want := range map[string]int{"at_tm2_participant_answers": 1, "at_tm2_participants": 3, "at_tm2_answer_access_log": 3} {
		var count int
		if err := db.Get(&count, "SELECT count(*) FROM "+ns+"."+pq.QuoteIdentifier(table)); err != nil || count != want {
			t.Fatalf("expected %d remaining %s records, got %d: %v", want, table, count, err)
		}
	}
}
