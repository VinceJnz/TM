package main

import (
	"api-server/v2/app/appCore"
	"api-server/v2/app/authorization"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gorilla/mux"
)

func TestClient2HistoryIsSeparateFromClient1AndAPI(t *testing.T) {
	t.Chdir(t.TempDir())
	for dir, shell := range map[string]string{"static": "original", "client2-dist": "vue"} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/index.html", []byte(shell), 0600); err != nil {
			t.Fatal(err)
		}
	}
	app := appCore.New(false)
	app.Settings.APIprefix = "/custom/v9"
	router := buildRouter(app)
	for path, want := range map[string]string{
		"/":                 "original",
		"/client2/":         "vue",
		"/client2/trips/12": "vue",
		"/client-config.js": `window.TM_CONFIG={"apiBase":"/custom/v9"};`,
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Body.String() != want {
			t.Errorf("%s got %d %q", path, w.Code, w.Body)
		}
	}
}

func TestEveryProtectedRouteDeclaresItsCapability(t *testing.T) {
	app := appCore.New(false)
	app.Settings.APIprefix = "/custom/v9"
	r := buildRouter(app)
	count := 0
	registered := map[string]bool{}
	err := r.Walk(func(route *mux.Route, _ *mux.Router, ancestors []*mux.Route) error {
		path, _ := route.GetPathTemplate()
		if strings.HasPrefix(path, app.Settings.APIprefix+"/booking-v2") {
			t.Errorf("retired booking route still registered: %s", path)
		}
		protected := false
		for _, parent := range ancestors {
			if parent.GetName() == "protected-api" {
				protected = true
			}
		}
		if protected {
			count++
			methods, _ := route.GetMethods()
			resource := strings.TrimPrefix(route.GetName(), "capability:")
			if len(methods) == 0 {
				t.Errorf("missing methods for %s", path)
			}
			for _, method := range methods {
				registered[resource+" "+method] = true
				if !authorization.SupportsScope(resource, method, "any") && !authorization.SupportsScope(resource, method, "own") {
					t.Errorf("unregistered permission %s %s on %s", resource, method, path)
				}
			}
			if !strings.HasPrefix(route.GetName(), "capability:") {
				t.Errorf("missing capability on %s", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count < 100 {
		t.Fatalf("only %d protected routes checked", count)
	}
	for _, policy := range authorization.Policies() {
		for _, method := range strings.Fields(policy.Methods) {
			if !registered[policy.Resource+" "+method] {
				t.Errorf("permission without a route: %s %s", policy.Resource, method)
			}
		}
	}
}

func TestPublicAndSessionRouteInventory(t *testing.T) {
	app := appCore.New(false)
	app.Settings.APIprefix = "/custom/v9"
	router := buildRouter(app)
	expected := map[string]string{
		"GET /auth/menuUser/":                    "public-api",
		"GET /auth/content/{page}/":              "public-api",
		"GET /auth/status":                       "public-api",
		"POST /auth/register":                    "public-api",
		"POST /auth/verify-registration":         "public-api",
		"POST /auth/login":                       "public-api",
		"POST /auth/verify-otp":                  "public-api",
		"POST /auth/login-password":              "public-api",
		"POST /auth/verify-password-otp":         "public-api",
		"POST /auth/forgot-password":             "public-api",
		"POST /auth/reset-password":              "public-api",
		"POST /auth/requestToken/":               "public-api",
		"GET /auth/oauth/debug":                  "public-api",
		"GET /auth/oauth/login":                  "public-api",
		"GET /auth/oauth/callback":               "public-api",
		"GET /auth/oauth/verify-email":           "public-api",
		"POST /auth/oauth/verify-email":          "public-api",
		"GET /auth/oauth/logout":                 "public-api",
		"GET /auth/oauth/me":                     "public-api",
		"POST /auth/oauth/complete-registration": "public-api",
		"POST /bookings/checkout/webhook":        "public-api",
		"GET /userAgeGroups":                     "public-api",
		"GET /userAgeGroups/{id:[0-9]+}":         "public-api",
		"GET /auth/menuList/":                    "session-api",
		"GET /auth/logout/":                      "session-api",
		"POST /auth/logout/":                     "session-api",
	}
	err := router.Walk(func(route *mux.Route, _ *mux.Router, ancestors []*mux.Route) error {
		path, err := route.GetPathTemplate()
		if err != nil || !strings.HasPrefix(path, app.Settings.APIprefix+"/") {
			return nil
		}
		group := ""
		if len(ancestors) > 0 {
			group = ancestors[0].GetName()
		}
		if group == "protected-api" {
			return nil
		}
		methods, err := route.GetMethods()
		if err != nil {
			t.Errorf("route %s has no declared methods", path)
			return nil
		}
		for _, method := range methods {
			key := method + " " + strings.TrimPrefix(path, app.Settings.APIprefix)
			if want, listed := expected[key]; !listed || group != want {
				t.Errorf("unexpected %s in route group %q", key, group)
				continue
			}
			delete(expected, key)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key, group := range expected {
		t.Errorf("missing %s in route group %q", key, group)
	}
}

func TestNestedAndAliasCapabilities(t *testing.T) {
	app := appCore.New(false)
	app.Settings.APIprefix = "/custom/v9"
	router := buildRouter(app)
	for _, tc := range []struct{ method, path, resource string }{
		{"GET", "/trips/10/bookings", "bookings"},
		{"GET", "/trips/edit-lookups", "trips"},
		{"GET", "/trips/questionnaire-choices", "trips"},
		{"PUT", "/trips/10/questionnaire", "trips"},
		{"GET", "/questionnaires/revisions/10", "questionnaires"},
		{"POST", "/questionnaires", "questionnaires"},
		{"GET", "/bookings/10/bookingPeople/questionnaire", "bookingPeople"},
		{"GET", "/myBookings/trips", "myBookings"},
		{"POST", "/bookings/checkout/confirm/10", "bookings"},
		{"POST", "/users/10/approval-email", "users"},
		{"GET", "/users/member-status-choices", "users"},
		{"GET", "/users/account-status-choices", "users"},
		{"PUT", "/securityAccessType/10", "securityAccessScope"},
	} {
		req := httptest.NewRequest(tc.method, app.Settings.APIprefix+tc.path, nil)
		var match mux.RouteMatch
		if !router.Match(req, &match) || match.Route.GetName() != "capability:"+tc.resource {
			t.Errorf("%s %s did not declare %s", tc.method, tc.path, tc.resource)
			continue
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session returned %d", tc.method, tc.path, response.Code)
		}
	}
}
