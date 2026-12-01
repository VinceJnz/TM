package handlerBooking

import (
	"api-server/v2/app/appCore"
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stripe/stripe-go/v84"
	"github.com/stripe/stripe-go/v84/webhook"
)

func TestSignedInventoryWebhookDoesNotWriteLegacyLedger(t *testing.T) {
	db := testdb.Open(t, "")
	if err := migrations.ApplyFresh(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.Get(&schema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	namespace := pq.QuoteIdentifier(bookingschema.Name(schema))
	if _, err := db.Exec(fmt.Sprintf(`
 INSERT INTO st_users(id,name,username,email) VALUES (100,'Hirer','inventory-hirer','hirer@example.test');
 INSERT INTO %[1]s.at_inventory(kind,name,units) VALUES ('equipment','Tent',1);
 INSERT INTO %[1]s.at_inventory_variants(inventory_id,name,charging_unit) VALUES (1,'Day rate','day');
 INSERT INTO %[1]s.at_inventory_reservations(owner_id,inventory_id,variant_id,arrival,departure,units,
  inventory_name,variant_name,charging_unit,total_minor,status)
 VALUES (100,1,1,CURRENT_DATE+1,CURRENT_DATE+2,1,'Tent','Day rate','day',1000,'pending_payment');
 INSERT INTO %[1]s.at_reservation_checkout(id,reservation_id,amount_minor,email,return_url,expires_at)
 VALUES('v2-synthetic',1,1000,'hirer@example.test','https://example.test',CURRENT_TIMESTAMP+interval '30 minutes');
 `, namespace)); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	app.Settings.StripeWebhookSecret = "synthetic-inventory-webhook"
	h := New(app)
	for _, amount := range []int{999, 1000, 1000} {
		payload := []byte(fmt.Sprintf(`{"id":"evt_inventory_%d","created":%d,"object":"event","api_version":%q,
   "type":"checkout.session.completed","data":{"object":{"id":"cs_inventory","object":"checkout.session",
   "payment_status":"paid","status":"complete","mode":"payment","amount_total":%d,"currency":"nzd",
   "metadata":{"tm_attempt":"v2-synthetic"}}}}`, amount, time.Now().Unix(), stripe.APIVersion, amount))
		signature := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: app.Settings.StripeWebhookSecret})
		req := httptest.NewRequest("POST", "/webhook", bytes.NewReader(payload))
		req.Header.Set("Stripe-Signature", signature.Header)
		response := httptest.NewRecorder()
		h.CheckoutWebhook(response, req)
		expected := 200
		if amount == 999 {
			expected = 400
		}
		if response.Code != expected {
			t.Fatalf("payment amount %d status=%d body=%s", amount, response.Code, response.Body.String())
		}
	}
	var state string
	var count, legacy int
	if err := db.QueryRow(fmt.Sprintf(`SELECT (SELECT status FROM %[1]s.at_inventory_reservations WHERE id=1),
  (SELECT count(*) FROM %[1]s.at_reservation_payments),(SELECT count(*) FROM at_payments)`, namespace)).Scan(&state, &count, &legacy); err != nil || state != "confirmed" || count != 1 || legacy != 0 {
		t.Fatalf("inventory reservation=%q inventory payments=%d legacy payments=%d error=%v", state, count, legacy, err)
	}
}
