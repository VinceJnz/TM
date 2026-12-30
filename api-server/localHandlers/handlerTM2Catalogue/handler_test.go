package handlerTM2Catalogue

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-server/v2/app/appCore"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/tm2catalogue"
	"api-server/v2/modelMethods/tm2cycles"
	"api-server/v2/models"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

func TestCatalogueAdminPublishesSharedStockAndRejectsOverlappingRates(t *testing.T) {
	db := testdb.Open(t, "")
	ctx := context.Background()
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var namespace string
	if err := db.Get(&namespace, tm2cycles.NamespaceQuery); err != nil {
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
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	Register(app, router)
	request := func(method, scope, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "/tm2/catalogue/admin", strings.NewReader(body))
		if scope != "" {
			r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: 10, AccessScope: scope}))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s (%s): got %d, want %d: %s", method, scope, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const lodge = `{"name":"Lodge","data":null,"visibility":"authenticated","stock_pools":[{"name":"Beds","stock_unit":"bed_night","quantity":30}],
	    "variants":[
	        {"name":"Adult","charge_unit":"night","pool_number":1,"price_minor":6000,"currency":"NZD","stock_code":"ADULT",
	         "rates":[{"age_group_id":1,"is_member":true}]},
	        {"name":"Youth","charge_unit":"night","pool_number":1,"price_minor":3000,"currency":"NZD","stock_code":"YOUTH",
	         "rates":[{"age_group_id":2,"is_member":true}]}
	    ]}`
	request(http.MethodGet, "", "", http.StatusUnauthorized)
	request(http.MethodPost, "own", lodge, http.StatusForbidden)
	request(http.MethodPost, "any", strings.Replace(lodge, `"age_group_id":2`, `"age_group_id":1`, 1), http.StatusConflict)
	empty := request(http.MethodGet, "any", "", http.StatusOK)
	if strings.TrimSpace(string(empty)) != "[]" {
		t.Fatalf("conflicting rates left a product behind: %s", empty)
	}
	request(http.MethodPost, "any", strings.Replace(lodge, `"stock_unit":"bed_night"`, `"stock_unit":"item_day"`, 1), http.StatusUnprocessableEntity)
	request(http.MethodPost, "any", lodge, http.StatusCreated)
	list := request(http.MethodGet, "any", "", http.StatusOK)
	var products []tm2catalogue.Product
	if err := json.Unmarshal(list, &products); err != nil || len(products) != 1 || products[0].State != "published" {
		t.Fatalf("expected one published product, got %s: %v", list, err)
	}
	var variants []struct {
		PoolID int64 `json:"stock_pool_id"`
	}
	if err := json.Unmarshal(products[0].Variants, &variants); err != nil || len(variants) != 2 ||
		variants[0].PoolID <= 0 || variants[0].PoolID != variants[1].PoolID {
		t.Fatalf("variants did not share stock: %s, %v", products[0].Variants, err)
	}
	if _, err := db.Exec("DELETE FROM " + pq.QuoteIdentifier(namespace) + ".at_tm2_products"); err == nil {
		t.Fatal("runtime can modify catalogue tables outside the restricted functions")
	}
}
