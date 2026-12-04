package stripe

import (
	"context"
	"errors"
	"strings"

	"api-server/v2/modelMethods/tm2bookings"
	"github.com/stripe/stripe-go/v84"
	"github.com/stripe/stripe-go/v84/checkout/session"
	"github.com/stripe/stripe-go/v84/refund"
)

const tm2RefundKey = "tm2_cancellation_refund"

func (g *Gateway) ReconcileTM2Refund(ctx context.Context, job tm2bookings.CancellationRefund) (string, string, error) {
	if g == nil || g.Client == nil {
		return "", "", errors.New("Stripe gateway unavailable")
	}
	client := session.Client{B: g.backend, Key: g.apiKey}
	params := &stripe.CheckoutSessionParams{}
	params.Context = ctx
	payment, err := client.Get(job.SessionID, params)
	if err != nil {
		return "", "", err
	}
	if payment.ID != job.SessionID || payment.Mode != stripe.CheckoutSessionModePayment ||
		payment.Status != stripe.CheckoutSessionStatusComplete || payment.PaymentStatus != stripe.CheckoutSessionPaymentStatusPaid ||
		(g.testMode && payment.Livemode) || payment.PaymentIntent == nil || payment.PaymentIntent.ID == "" ||
		string(payment.Currency) != strings.ToLower(job.Currency) || job.AmountMinor <= 0 || payment.AmountTotal < job.AmountMinor {
		return "", "", errors.New("original TM2 payment does not match the refund")
	}
	refunds := refund.Client{B: g.backend, Key: g.apiKey}
	result, err := tm2RefundForPayment(ctx, refunds, payment.PaymentIntent.ID, job)
	if err != nil {
		return "", "", err
	}
	if result.ID == "" || (job.ProviderID != "" && result.ID != job.ProviderID) ||
		result.PaymentIntent == nil || result.PaymentIntent.ID != payment.PaymentIntent.ID ||
		result.Metadata[tm2RefundKey] != job.Key || result.Amount != job.AmountMinor ||
		string(result.Currency) != strings.ToLower(job.Currency) {
		return "", "", errors.New("Stripe refund response did not match the cancellation")
	}
	switch result.Status {
	case stripe.RefundStatusSucceeded:
		return result.ID, "succeeded", nil
	case stripe.RefundStatusFailed, stripe.RefundStatusCanceled:
		return result.ID, "failed", nil
	case stripe.RefundStatusPending, stripe.RefundStatusRequiresAction:
		return result.ID, "submitted", nil
	default:
		return "", "", errors.New("unknown Stripe refund state")
	}
}

func tm2RefundForPayment(ctx context.Context, client refund.Client, paymentIntent string, job tm2bookings.CancellationRefund) (*stripe.Refund, error) {
	if job.ProviderID != "" {
		params := &stripe.RefundParams{}
		params.Context = ctx
		return client.Get(job.ProviderID, params)
	}
	// Search by intent and operation key to recover from a lost response even
	// after Stripe has removed the request's idempotency key.
	list := &stripe.RefundListParams{PaymentIntent: stripe.String(paymentIntent)}
	list.Context = ctx
	list.Limit = stripe.Int64(100)
	it := client.List(list)
	var existing *stripe.Refund
	for count := 0; it.Next(); count++ {
		if count >= 1000 {
			return nil, errors.New("Stripe refund lookup exceeded its bound")
		}
		candidate := it.Refund()
		if candidate.Metadata[tm2RefundKey] == job.Key {
			if existing != nil {
				return nil, errors.New("multiple Stripe refunds for the same cancellation")
			}
			existing = candidate
		}
	}
	if it.Err() != nil {
		return nil, it.Err()
	}
	if existing != nil {
		return existing, nil
	}
	params := &stripe.RefundParams{
		Amount: stripe.Int64(job.AmountMinor), PaymentIntent: stripe.String(paymentIntent),
		Reason: stripe.String("requested_by_customer"),
	}
	params.Context = ctx
	params.SetIdempotencyKey(job.Key)
	params.AddMetadata(tm2RefundKey, job.Key)
	return client.New(params)
}
