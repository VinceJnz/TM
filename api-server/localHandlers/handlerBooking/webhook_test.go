package handlerBooking

import (
	"api-server/v2/app/appCore"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/tm2cycles"
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/lib/pq"
	"github.com/stripe/stripe-go/v84"
	"github.com/stripe/stripe-go/v84/webhook"
)

func TestWebhookRejectsUnsignedAndUnpaidEvents(t *testing.T) {
	app := appCore.New(false)
	app.Settings.StripeWebhookSecret = "synthetic-webhook-secret"
	h := New(app)
	for _, signed := range []bool{false, true} {
		payload := []byte(fmt.Sprintf(`{"id":"synthetic-event","object":"event","api_version":%q,"type":"checkout.session.completed","data":{"object":{"id":"checkout","object":"checkout.session","payment_status":"unpaid","status":"complete","mode":"payment","amount_total":1000,"currency":"nzd"}}}`, stripe.APIVersion))
		r := httptest.NewRequest("POST", "/webhook", bytes.NewReader(payload))
		if signed {
			signature := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: app.Settings.StripeWebhookSecret})
			r.Header.Set("Stripe-Signature", signature.Header)
		}
		w := httptest.NewRecorder()
		h.CheckoutWebhook(w, r)
		if w.Code != 400 {
			t.Fatalf("signed=%v: expected 400, got %d", signed, w.Code)
		}
	}
}

func TestSignedMembershipWebhookExtendsCoverageOnce(t *testing.T) {
	db := testdb.Open(t, "")
	ctx := context.Background()
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.Get(&schema, tm2cycles.NamespaceQuery); err != nil {
		t.Fatal(err)
	}
	namespace := pq.QuoteIdentifier(schema)
	var id int64
	if err := db.Get(&id, `WITH account AS (
		INSERT INTO st_users (name, username, email, member_status_id, membership_validity)
		VALUES ('Synthetic', 'signed-membership', 'synthetic@example.test', 1, '[2026-10-01,2027-10-01)') RETURNING id
	), cycle AS (
		INSERT INTO `+namespace+`.at_tm2_membership_cycles (starts_on, ends_on)
		VALUES ('2027-10-01', '2028-10-01') RETURNING id
	), reviewer AS (
		INSERT INTO st_users (name,username,email) VALUES ('Reviewer','approval-review','review@example.test') RETURNING id
	), approval AS (
		INSERT INTO at_tm2_membership_applications(user_id,cycle_id,status,version,decided_by,decided_at)
		SELECT account.id,cycle.id,'approved',2,reviewer.id,now() FROM account CROSS JOIN cycle CROSS JOIN reviewer
		RETURNING user_id
	), product AS (
		INSERT INTO `+namespace+`.at_tm2_products (name) VALUES ('Synthetic annual dues') RETURNING id
	), variant AS (
		INSERT INTO `+namespace+`.at_tm2_variants (product_id, name, price_minor, currency, charge_unit, stock_code)
		SELECT id, 'Annual', 6000, 'NZD', 'membership_term', 'SYNTHETIC' FROM product RETURNING id
	)
	INSERT INTO `+namespace+`.at_tm2_membership_purchases
	    (user_id, cycle_id, variant_id, product_name, variant_name, valid_dates, full_price_minor, amount_minor, currency, accepted_at, expires_at)
	SELECT account.id, cycle.id, variant.id, 'Synthetic annual dues', 'Annual',
	    '[2027-10-01,2028-10-01)', 6000, 6000, 'NZD', '2026-12-04 00:00+00', '2026-12-05 00:00+00'
	FROM account CROSS JOIN cycle CROSS JOIN variant CROSS JOIN approval RETURNING id`); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	app.Settings.StripeWebhookSecret = "synthetic-membership-secret"
	handler := New(app)
	const paidAt = 1796346000 // 2026-12-04 01:00 UTC.
	for _, want := range []int{409, 200, 200} {
		amount := 6000
		if want == 409 {
			amount = 5999
		}
		payload := []byte(fmt.Sprintf(`{"id":"membership-event","object":"event","api_version":%q,
			"type":"checkout.session.completed","created":%d,"data":{"object":{"id":"cs_membership","object":"checkout.session",
			"payment_status":"paid","status":"complete","mode":"payment","amount_total":%d,"currency":"nzd",
			"metadata":{"tm2_membership_purchase":%q}}}}`, stripe.APIVersion, paidAt, amount, fmt.Sprint(id)))
		r := httptest.NewRequest("POST", "/webhook", bytes.NewReader(payload))
		signature := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: app.Settings.StripeWebhookSecret})
		r.Header.Set("Stripe-Signature", signature.Header)
		w := httptest.NewRecorder()
		handler.CheckoutWebhook(w, r)
		if w.Code != want {
			t.Fatalf("expected %d, got %d: %s", want, w.Code, w.Body.String())
		}
	}
	var settled bool
	if err := db.Get(&settled, `SELECT membership_validity = '[2026-10-01,2028-10-01)'::daterange
		AND (SELECT count(*) FROM `+namespace+`.at_tm2_membership_terms WHERE purchase_id = $1) = 1
		FROM st_users WHERE username = 'signed-membership'`, id); err != nil || !settled {
		t.Fatalf("expected one paid term and extended coverage: %t, %v", settled, err)
	}
}
