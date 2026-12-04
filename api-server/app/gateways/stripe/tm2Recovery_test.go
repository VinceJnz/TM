package stripe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"api-server/v2/modelMethods/tm2bookings"
	sdk "github.com/stripe/stripe-go/v84"
)

func TestTM2CheckoutLookupValidatesFrozenAmountAndCapturedTime(t *testing.T) {
	started := time.Unix(1796342400, 0)
	expires := started.Add(45 * time.Minute)
	captured := started.Add(30 * time.Second)
	var amount atomic.Int64
	amount.Store(6000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/v1/checkout/sessions" || r.URL.Query().Get("created[gte]") == "" {
			t.Error("checkout lookup did not search the recorded creation window")
		}
		charge := map[string]any{"id": "ch_test", "object": "charge", "created": captured.Unix(),
			"paid": true, "captured": true, "payment_method_details": map[string]any{"type": "card", "card": map[string]any{}}}
		paid := map[string]any{"id": "cs_recovered", "object": "checkout.session", "mode": "payment",
			"status": "complete", "payment_status": "paid", "amount_total": amount.Load(),
			"currency": "nzd", "expires_at": expires.Unix(), "metadata": map[string]string{"tm2_membership_purchase": "7"},
			"payment_intent": map[string]any{"id": "pi_test", "object": "payment_intent", "latest_charge": charge}}
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "has_more": false, "data": []any{paid}})
	}))
	defer server.Close()
	gateway := NewFromKey("sk_test_synthetic-recovery", "", true)
	gateway.backend = sdk.GetBackendWithConfig(sdk.APIBackend,
		&sdk.BackendConfig{URL: sdk.String(server.URL), HTTPClient: server.Client(), MaxNetworkRetries: sdk.Int64(0)})
	attempt := tm2bookings.RecoveryAttempt{ID: 7, Membership: true, Currency: "NZD", AmountMinor: 6000,
		StartedAt: started, ExpiresAt: expires}
	result, err := gateway.LookupTM2Checkout(context.Background(), attempt)
	if err != nil || result == nil || !result.Paid || !result.PaidAt.Equal(captured) {
		t.Fatalf("captured payment did not match the frozen attempt: %+v: %v", result, err)
	}
	amount.Store(5999)
	if _, err := gateway.LookupTM2Checkout(context.Background(), attempt); err == nil {
		t.Fatal("lookup accepted a mismatched payment")
	}
}
