package handlerTM2Cycles

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"api-server/v2/app/appCore"
	"github.com/gorilla/mux"
)

func TestApplicationRouteCapabilitiesAndSessions(t *testing.T) {
	router := mux.NewRouter()
	Register(appCore.New(false), router)
	for _, tc := range []struct{ method, path, resource string }{
		{"GET", "membership-summary", "tm2MembershipOffers"},
		{"GET", "membership-history", "tm2MembershipOffers"},
		{"GET", "membership-applications", "tm2MembershipOffers"},
		{"POST", "membership-applications", "tm2MembershipOffers"},
		{"GET", "membership-approvals", "tm2MembershipApprovals"},
		{"POST", "membership-approvals/45", "tm2MembershipApprovals"},
		{"GET", "membership-policy", "tm2MembershipPolicy"},
		{"PUT", "membership-policy", "tm2MembershipPolicy"},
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
