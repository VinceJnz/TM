package handlerTM2Cycles

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-server/v2/app/appCore"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/models"
	"github.com/gorilla/mux"
)

func TestMembershipCycleAdministration(t *testing.T) {
	db := testdb.Open(t, "")
	if err := migrations.ApplyFresh(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	Register(app, router)
	request := func(path, method, scope, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if scope != "" {
			session := &models.Session{UserID: 1, AccessScope: scope}
			r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, session))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s (%q): status %d, want %d: %s", method, scope, w.Code, want, w.Body.String())
		}
		return w
	}
	const cycle = `{"starts_on":"2026-10-01","ends_on":"2027-10-01"}`
	const cycles = "/tm2/membership-cycles"
	request(cycles, http.MethodPost, "", cycle, http.StatusUnauthorized)
	request(cycles, http.MethodPost, "own", cycle, http.StatusForbidden)
	request(cycles, http.MethodPost, "any", `{"starts_on":"2026-10-01","ends_on":"2026-10-01"}`, http.StatusUnprocessableEntity)
	request(cycles, http.MethodPost, "any", cycle, http.StatusCreated)
	request(cycles, http.MethodPost, "any", cycle, http.StatusConflict)
	request(cycles, http.MethodPost, "any", `{"starts_on":"2027-10-01","ends_on":"2028-10-01"}`, http.StatusCreated)
	request(cycles, http.MethodGet, "own", "", http.StatusForbidden)
	list := request(cycles, http.MethodGet, "any", "", http.StatusOK)
	if !strings.Contains(list.Body.String(), "2027-10-01") {
		t.Fatal(list.Body.String())
	}
	const offers = "/tm2/membership-offers"
	request(offers, http.MethodGet, "", "", http.StatusUnauthorized)
	list = request(offers, http.MethodGet, "own", "", http.StatusOK)
	if strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatal(list.Body.String())
	}
	var grants int
	if err := db.Get(&grants, `SELECT count(*) FROM st_group_resource gr
		JOIN st_group g ON g.id = gr.group_id
		JOIN et_resource r ON r.id = gr.resource_id
		JOIN et_access_level method ON method.id = gr.access_level_id
		JOIN et_access_scope scope ON scope.id = gr.access_scope_id
		WHERE g.system_key IN ('admin', 'sysadmin') AND lower(r.name) = 'tm2membershipcycles'
		AND lower(method.name) IN ('get', 'post') AND lower(scope.name) = 'any'`); err != nil || grants != 4 {
		t.Fatalf("wanted four built-in cycle grants, got %d: %v", grants, err)
	}
}
