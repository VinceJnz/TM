package handlerTM2Cycles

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
	"api-server/v2/models"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

func TestExactManualMembershipPaymentRequiresAdministratorAndSettlesOnce(t *testing.T) {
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
	    INSERT INTO st_users (id,name,username,email,user_birth_date,user_account_status_id)
	    VALUES (11,'First member','manual-first','first@example.test','1990-01-01',2),
	           (12,'Second member','manual-second','second@example.test','1990-01-01',2),
	           (13,'Administrator','manual-admin','admin@example.test','1990-01-01',2);
	    INSERT INTO __test__.at_tm2_products (name,state,visibility) VALUES ('Membership','published','authenticated');
	    INSERT INTO __test__.at_tm2_variants (product_id,name,price_minor,currency,charge_unit,stock_code)
	    VALUES (1,'Annual',7300,'NZD','membership_term','MANUAL'),(1,'Free term',0,'NZD','membership_term','FREE');
	    INSERT INTO __test__.at_tm2_variant_rates (product_id,variant_id,age_group_id,is_member)
	    SELECT 1,1,id,true FROM et_user_age_groups WHERE lower(age_group)='adult';
	    INSERT INTO __test__.at_tm2_membership_cycles (starts_on,ends_on)
	    SELECT local_day-364,local_day+1 FROM (SELECT (now() AT TIME ZONE 'Pacific/Auckland')::date AS local_day) AS date;
	`, "__test__", ns)
	if _, err := db.Exec(fixture); err != nil {
		t.Fatal(err)
	}
	// An existing membership rate tagged for members must also work for a new applicant.
	const countOffers = "SELECT count(*) FROM membership_offers(11,(now() AT TIME ZONE 'Pacific/Auckland')::date)"
	var offers int
	if err := db.Get(&offers, countOffers); err != nil || offers != 1 {
		t.Fatalf("expected one joining offer, got %d: %v", offers, err)
	}
	if _, err := db.Exec("INSERT INTO " + ns + ".at_tm2_variant_rates (product_id,variant_id,age_group_id,is_member) SELECT 1,1,id,false FROM et_user_age_groups WHERE lower(age_group)='adult'"); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&offers, countOffers); err != nil || offers != 1 {
		t.Fatalf("duplicate offer for combined flags, got %d: %v", offers, err)
	}
	var dates struct {
		Start string `db:"starts_on"`
		End   string `db:"ends_on"`
	}
	if err := db.Get(&dates, "SELECT (ends_on-1)::text AS starts_on,ends_on::text AS ends_on FROM "+ns+".at_tm2_membership_cycles"); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	Register(app, router)
	RegisterManualPayments(app, router)
	request := func(method, path string, user int, scope, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: user, AccessScope: scope}))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s for %d/%s: got %d, want %d: %s", method, path, user, scope, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	start := fmt.Sprintf(`{"cycle_id":1,"variant_id":1,"amount_minor":20,"currency":"NZD","starts_on":%q,"ends_on":%q}`, dates.Start, dates.End)
	const applications = "/tm2/membership-applications"
	const review = "/tm2/membership-approvals"
	const policy = "/tm2/membership-policy"
	const submission = `{"cycle_id":1}`
	const approve = `{"version":1,"status":"approved"}`
	request("GET", review, 11, "own", "", 403)
	request("GET", policy, 11, "own", "", 403)
	request("PUT", policy, 11, "own", `{"version":1,"same_checkout":true}`, 403)
	if !strings.Contains(request("GET", policy, 13, "any", "", 200), `"same_checkout":false`) {
		t.Fatal("pricing should default off")
	}
	request("PUT", policy, 13, "any", `{"version":1,"same_checkout":true}`, 204)
	request("PUT", policy, 13, "any", `{"version":1,"same_checkout":false}`, 409)
	request("POST", applications, 11, "own", `{"cycle_id":99}`, 409)
	request("POST", applications, 11, "own", submission, 201)
	request("POST", applications, 11, "own", submission, 409)
	if body := request("POST", "/tm2/membership-checkout", 11, "own", start, 409); !strings.Contains(body, "membership_approval_required") {
		t.Fatal(body)
	}
	if strings.Contains(request("GET", applications+"?user_id=11", 12, "any", "", 200), "First member") {
		t.Fatal("application leaked")
	}
	request("POST", review+"/1", 11, "any", approve, 409)
	request("POST", review+"/1", 13, "own", approve, 403)
	request("POST", review+"/1", 13, "any", `{"version":1,"status":"declined"}`, 422)
	request("POST", review+"/1", 13, "any", `{"version":1,"status":"declined","reason":"Check account"}`, 204)
	request("POST", review+"/1", 13, "any", approve, 409)
	request("POST", "/tm2/membership-checkout", 11, "own", start, 409)
	for _, user := range []int{11, 12, 13} {
		raw := request("POST", applications, user, "own", submission, 201)
		var result struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		actor := 13
		if user == 13 {
			actor = 12
		}
		path := fmt.Sprintf("%s/%d", review, result.ID)
		request("POST", path, actor, "any", `{"status":"approved"}`, 409)
		request("POST", path, actor, "any", approve, 204)
	}
	if !strings.Contains(request("GET", review, 13, "any", "", 200), "Check account") {
		t.Fatal("missing decision history")
	}
	if !strings.Contains(request("GET", "/tm2/membership-summary", 11, "own", "", 200), `"active":false`) {
		t.Fatal("approval activated membership")
	}
	var ids []int64
	for _, user := range []int{11, 11, 12} {
		var result struct {
			State string `json:"state"`
			ID    int64  `json:"manual_payment_id"`
		}
		raw := request(http.MethodPost, "/tm2/membership-checkout", user, "own", start, http.StatusOK)
		if err := json.Unmarshal([]byte(raw), &result); err != nil || result.State != "manual" || result.ID <= 0 {
			t.Fatalf("manual payment not prepared without a card provider: %s: %v", raw, err)
		}
		ids = append(ids, result.ID)
	}
	if ids[0] != ids[1] || ids[0] == ids[2] {
		t.Fatalf("manual payment reference not scoped and reused correctly: %v", ids)
	}
	var before int
	if err := db.Get(&before, "SELECT count(*) FROM "+ns+".at_tm2_membership_terms"); err != nil || before != 0 {
		t.Fatalf("membership became valid before the deposit was confirmed: %d: %v", before, err)
	}
	const path = "/tm2/manual-membership-payments"
	request(http.MethodGet, path, 11, "own", "", http.StatusForbidden)
	own := request(http.MethodGet, "/tm2/my-manual-membership-payments", 11, "own", "", http.StatusOK)
	if !strings.Contains(own, "First member") || strings.Contains(own, "Second member") {
		t.Fatalf("member payment list returned another member's record: %s", own)
	}
	first := fmt.Sprintf("%s/%d", path, ids[0])
	second := fmt.Sprintf("%s/%d", path, ids[2])
	amount := func(minor int, deposit string) string {
		return fmt.Sprintf(`{"amount_minor":%d,"received_on":%q,"deposit_reference":%q}`, minor, dates.Start, deposit)
	}
	request(http.MethodPost, first, 11, "own", amount(20, "synthetic deposit"), http.StatusForbidden)
	request(http.MethodPost, first, 13, "any", amount(21, "synthetic deposit"), http.StatusUnprocessableEntity)
	request(http.MethodPost, first, 13, "any", amount(20, "synthetic deposit"), http.StatusNoContent)
	request(http.MethodPost, first, 13, "any", amount(20, "synthetic deposit"), http.StatusNoContent)
	request(http.MethodPost, second, 13, "any", amount(20, "Synthetic Deposit"), http.StatusConflict)
	request(http.MethodPost, second, 13, "any", amount(20, "second deposit"), http.StatusNoContent)
	if !strings.Contains(request("GET", "/tm2/membership-summary", 11, "own", "", 200), `"active":true`) {
		t.Fatal("expected active membership")
	}
	if !strings.Contains(request("GET", "/tm2/membership-summary?on="+dates.End, 11, "own", "", 200), `"eligible":false`) {
		t.Fatal("exclusive end incorrectly eligible")
	}
	if raw := request("GET", "/tm2/membership-history", 11, "own", "", 200); strings.Count(raw, `"state":"confirmed"`) != 1 {
		t.Fatal(raw)
	}
	if strings.Contains(request("GET", "/tm2/membership-history?user_id=11", 13, "any", "", 200), "confirmed") {
		t.Fatal("purchase leaked")
	}
	var count int
	if err := db.Get(&count, `SELECT count(*) FROM st_users WHERE id IN (11,12) AND member_status_id=1
		AND membership_validity=daterange($1::date,$2::date,'[)')`, dates.Start, dates.End); err != nil || count != 2 {
		t.Fatalf("expected two confirmed membership terms with the exact dates: %d: %v", count, err)
	}
	if _, err := db.Exec("INSERT INTO "+ns+".at_tm2_membership_cycles (starts_on,ends_on) VALUES ($1::date,$1::date+365)", dates.End); err != nil {
		t.Fatal(err)
	}
	renewal := request("GET", "/tm2/membership-offers", 11, "own", "", 200)
	if strings.Count(renewal, `"cycle_id":2`) != 1 || !strings.Contains(renewal, `"amount_minor":7300`) {
		t.Fatalf("expected one full renewal fee: %s", renewal)
	}
	request("POST", applications, 11, "own", `{"cycle_id":2}`, 201)
	if _, err := db.Exec("UPDATE " + ns + ".at_tm2_variant_rates SET variant_id=2"); err != nil {
		t.Fatal(err)
	}
	free := fmt.Sprintf(`{"cycle_id":1,"variant_id":2,"amount_minor":0,"currency":"NZD","starts_on":%q,"ends_on":%q}`, dates.Start, dates.End)
	body := request(http.MethodPost, "/tm2/membership-checkout", 13, "own", free, http.StatusOK)
	if !strings.Contains(body, `"state":"confirmed"`) {
		t.Fatalf("no-charge membership did not confirm: %s", body)
	}
}
