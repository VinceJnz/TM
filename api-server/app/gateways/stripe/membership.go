package stripe

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"api-server/v2/modelMethods/tm2bookings"
	"api-server/v2/modelMethods/tm2cycles"
	stripe "github.com/stripe/stripe-go/v84"
	"github.com/stripe/stripe-go/v84/checkout/session"
)

func (g *Gateway) CreateMembershipCheckout(ctx context.Context, purchase tm2cycles.Purchase) (string, string, error) {
	result, err := g.createTM2Checkout(ctx, tm2Checkout{
		ID: purchase.ID, Amount: purchase.AmountMinor, Currency: purchase.Currency,
		Title: purchase.ProductName + " – " + purchase.VariantName, Email: purchase.CheckoutEmail,
		Expires: purchase.CheckoutExpires, ReturnRoute: "/client2/membership",
		KeyPrefix: "tm2-membership-", MetadataKey: "tm2_membership_purchase",
	})
	if err != nil {
		return "", "", err
	}
	return result.ID, result.URL, nil
}

func (g *Gateway) CreateTM2BookingCheckout(ctx context.Context, attempt tm2bookings.PaymentAttempt) (string, string, error) {
	result, err := g.createTM2Checkout(ctx, tm2Checkout{
		ID: attempt.ID.Int64, Amount: attempt.AmountMinor.Int64, Currency: attempt.Currency.String,
		Title: "Trip Manager booking", Email: attempt.CheckoutEmail.String,
		Expires: attempt.CheckoutExpires.Time, ReturnRoute: "/tm2bookings",
		KeyPrefix: "tm2-booking-", MetadataKey: "tm2_booking_attempt",
	})
	if err != nil {
		return "", "", err
	}
	return result.ID, result.URL, nil
}

type tm2Checkout struct {
	ID, Amount                                                  int64
	Currency, Title, Email, ReturnRoute, KeyPrefix, MetadataKey string
	Expires                                                     time.Time
}

func (g *Gateway) createTM2Checkout(ctx context.Context, checkout tm2Checkout) (*stripe.CheckoutSession, error) {
	if g == nil || g.Client == nil {
		return nil, errors.New("Stripe gateway unavailable")
	}
	origin, err := url.Parse(g.Domain)
	if err != nil || origin.Scheme != "https" || origin.Host == "" {
		return nil, errors.New("Stripe return origin unavailable")
	}
	origin.Path, origin.RawPath, origin.RawQuery, origin.Fragment = checkout.ReturnRoute, "", "", ""
	if checkout.ReturnRoute == "/tm2bookings" {
		origin.Path, origin.Fragment = "/", checkout.ReturnRoute
	}
	id := strconv.FormatInt(checkout.ID, 10)
	currency := strings.ToLower(checkout.Currency)
	params := &stripe.CheckoutSessionParams{
		Mode: stripe.String("payment"), ExpiresAt: stripe.Int64(checkout.Expires.Unix()),
		PaymentMethodTypes: []*string{stripe.String("card")},
		SuccessURL:         stripe.String(origin.String()), CancelURL: stripe.String(origin.String()),
		LineItems: []*stripe.CheckoutSessionLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
				Currency: stripe.String(currency), UnitAmount: stripe.Int64(checkout.Amount),
				ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
					Name: stripe.String(checkout.Title),
				},
			},
		}},
	}
	email := checkout.Email
	if g.RecipientOverride != "" {
		email = g.RecipientOverride
	}
	if email != "" {
		params.CustomerEmail = stripe.String(email)
	}
	params.Context = ctx
	params.SetIdempotencyKey(checkout.KeyPrefix + id)
	params.AddMetadata(checkout.MetadataKey, id)
	client := session.Client{B: g.backend, Key: g.apiKey}
	created, err := client.New(params)
	if err != nil {
		return nil, err
	}
	if created.ID == "" || created.URL == "" || (g.testMode && created.Livemode) ||
		created.Metadata[checkout.MetadataKey] != id ||
		created.AmountTotal != checkout.Amount || string(created.Currency) != currency ||
		created.Mode != stripe.CheckoutSessionModePayment {
		return nil, errors.New("Stripe checkout response did not match the quote")
	}
	return created, nil
}
