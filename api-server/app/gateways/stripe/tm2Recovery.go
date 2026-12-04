package stripe

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"api-server/v2/app/services/checkout"
	"api-server/v2/modelMethods/tm2bookings"
	"github.com/stripe/stripe-go/v84"
	"github.com/stripe/stripe-go/v84/checkout/session"
)

func (g *Gateway) LookupTM2Checkout(ctx context.Context, attempt tm2bookings.RecoveryAttempt) (*checkout.Session, error) {
	if g == nil || g.Client == nil {
		return nil, errors.New("Stripe gateway unavailable")
	}
	key := "tm2_booking_attempt"
	if attempt.Membership {
		key = "tm2_membership_purchase"
	}
	attemptID := strconv.FormatInt(attempt.ID, 10)
	validate := func(result *stripe.CheckoutSession) (*checkout.Session, error) {
		if result.ID == "" || result.Metadata[key] != attemptID || (g.testMode && result.Livemode) ||
			(attempt.SessionID != "" && result.ID != attempt.SessionID) ||
			result.Mode != stripe.CheckoutSessionModePayment || result.ExpiresAt != attempt.ExpiresAt.Unix() ||
			result.AmountTotal != attempt.AmountMinor || string(result.Currency) != strings.ToLower(attempt.Currency) {
			return nil, errors.New("provider session does not match TM2 checkout attempt")
		}
		matched := checkoutResult(result)
		matched.AttemptID = attemptID
		return &matched, nil
	}
	client := session.Client{B: g.backend, Key: g.apiKey}
	if attempt.SessionID != "" {
		params := &stripe.CheckoutSessionParams{}
		params.Context = ctx
		params.AddExpand("payment_intent.latest_charge")
		result, err := client.Get(attempt.SessionID, params)
		if err != nil {
			return nil, err
		}
		return validate(result)
	}
	params := &stripe.CheckoutSessionListParams{CreatedRange: &stripe.RangeQueryParams{
		GreaterThanOrEqual: attempt.StartedAt.Add(-time.Minute).Unix(), LesserThanOrEqual: attempt.ExpiresAt.Unix(),
	}}
	params.Context = ctx
	params.Limit = stripe.Int64(100)
	params.AddExpand("data.payment_intent.latest_charge")
	items := client.List(params)
	var found *checkout.Session
	for count := 0; items.Next(); count++ {
		if count >= 1000 {
			return nil, errors.New("TM2 checkout lookup exceeded its bound")
		}
		result := items.CheckoutSession()
		if result.Metadata[key] != attemptID {
			continue
		}
		if found != nil {
			return nil, errors.New("multiple provider sessions match the same TM2 attempt")
		}
		var err error
		found, err = validate(result)
		if err != nil {
			return nil, err
		}
	}
	return found, items.Err()
}
