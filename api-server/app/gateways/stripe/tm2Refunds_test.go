package stripe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"api-server/v2/modelMethods/tm2bookings"
	sdk "github.com/stripe/stripe-go/v84"
)

func TestTM2RefundRecoversLostResponseWithoutSecondRefund(t *testing.T) {
	var created atomic.Int32
	const key = "tm2-refund-synthetic"
	obj := map[string]any{"id": "re_test", "object": "refund", "payment_intent": "pi_test",
		"amount": 701, "currency": "nzd", "status": "succeeded", "metadata": map[string]string{tm2RefundKey: key}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/checkout/sessions/cs_test":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "cs_test", "object": "checkout.session",
				"payment_intent": "pi_test", "mode": "payment", "status": "complete", "payment_status": "paid",
				"amount_total": 1001, "currency": "nzd"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/refunds":
			if r.URL.Query().Get("payment_intent") != "pi_test" {
				t.Error("refund lookup was not scoped to the original intent")
			}
			items := []any{}
			if created.Load() != 0 {
				items = append(items, obj)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "has_more": false, "data": items})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/refunds":
			if err := r.ParseForm(); err != nil || r.Form.Get("payment_intent") != "pi_test" ||
				r.Form.Get("amount") != "701" || r.Form.Get("metadata["+tm2RefundKey+"]") != key ||
				r.Header.Get("Idempotency-Key") != key {
				t.Error("refund request did not include the frozen amount, intent, or key")
			}
			created.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"type": "api_error", "message": "synthetic lost response"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	gateway := NewFromKey("sk_test_synthetic-refund", "", true)
	gateway.backend = sdk.GetBackendWithConfig(sdk.APIBackend,
		&sdk.BackendConfig{URL: sdk.String(server.URL), HTTPClient: server.Client(), MaxNetworkRetries: sdk.Int64(0)})
	job := tm2bookings.CancellationRefund{SessionID: "cs_test", Currency: "NZD", AmountMinor: 701, Key: key}
	if _, _, err := gateway.ReconcileTM2Refund(context.Background(), job); err == nil {
		t.Fatal("lost provider response was reported as successful")
	}
	id, state, err := gateway.ReconcileTM2Refund(context.Background(), job)
	if err != nil || id != "re_test" || state != "succeeded" || created.Load() != 1 {
		t.Fatalf("refund recovery got %q, %q, %d creates: %v", id, state, created.Load(), err)
	}
}
