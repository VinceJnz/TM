package stripe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api-server/v2/modelMethods/tm2cycles"
	sdk "github.com/stripe/stripe-go/v84"
)

func TestMembershipCheckoutUsesFrozenOffer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Header.Get("Idempotency-Key") != "tm2-membership-19" ||
			r.Form.Get("metadata[tm2_membership_purchase]") != "19" ||
			r.Form.Get("line_items[0][price_data][unit_amount]") != "1479" ||
			r.Form.Get("payment_method_types[0]") != "card" ||
			r.Form.Get("customer_email") != "tester@example.test" ||
			r.Form.Get("success_url") != "https://app.example.test/#/tm2membershipoffers" {
			t.Error("membership session did not use the frozen offer and configured return origin")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"cs_test_synthetic","object":"checkout.session","url":"https://checkout.example.test","amount_total":1479,"currency":"nzd","mode":"payment","metadata":{"tm2_membership_purchase":"19"}}`))
	}))
	defer server.Close()
	gateway := NewFromKey("sk_test_synthetic-membership", "https://app.example.test/api/v2", true)
	gateway.backend = sdk.GetBackendWithConfig(sdk.APIBackend, &sdk.BackendConfig{
		URL: sdk.String(server.URL), HTTPClient: server.Client(), MaxNetworkRetries: sdk.Int64(0),
	})
	gateway.RecipientOverride = "tester@example.test"
	purchase := tm2cycles.Purchase{
		ID: 19, AmountMinor: 1479, Currency: "NZD", ProductName: "Annual membership",
		VariantName: "Standard", CheckoutEmail: "synthetic@example.test",
		CheckoutExpires: time.Now().Add(time.Hour),
	}
	if id, url, err := gateway.CreateMembershipCheckout(context.Background(), purchase); err != nil || id == "" || url != "https://checkout.example.test" {
		t.Fatal(url, err)
	}
}
