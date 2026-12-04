package stripe

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"api-server/v2/modelMethods/tm2cycles"
	stripe "github.com/stripe/stripe-go/v84"
	"github.com/stripe/stripe-go/v84/checkout/session"
)

func (g *Gateway) CreateMembershipCheckout(ctx context.Context, purchase tm2cycles.Purchase) (string, error) {
	if g == nil || g.Client == nil {
		return "", errors.New("Stripe gateway unavailable")
	}
	origin, err := url.Parse(g.Domain)
	if err != nil || origin.Scheme != "https" || origin.Host == "" {
		return "", errors.New("Stripe return origin unavailable")
	}
	origin.Path, origin.RawPath, origin.RawQuery, origin.Fragment = "/", "", "", "/tm2membershipoffers"
	purchaseID := strconv.FormatInt(purchase.ID, 10)
	currency := strings.ToLower(purchase.Currency)
	params := &stripe.CheckoutSessionParams{
		Mode: stripe.String("payment"), ExpiresAt: stripe.Int64(purchase.CheckoutExpires.Unix()),
		PaymentMethodTypes: []*string{stripe.String("card")},
		SuccessURL:         stripe.String(origin.String()), CancelURL: stripe.String(origin.String()),
		LineItems: []*stripe.CheckoutSessionLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
				Currency: stripe.String(currency), UnitAmount: stripe.Int64(purchase.AmountMinor),
				ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
					Name: stripe.String(purchase.ProductName + " – " + purchase.VariantName),
				},
			},
		}},
	}
	email := purchase.CheckoutEmail
	if g.RecipientOverride != "" {
		email = g.RecipientOverride
	}
	if email != "" {
		params.CustomerEmail = stripe.String(email)
	}
	params.Context = ctx
	params.SetIdempotencyKey("tm2-membership-" + purchaseID)
	params.AddMetadata("tm2_membership_purchase", purchaseID)
	client := session.Client{B: g.backend, Key: g.apiKey}
	created, err := client.New(params)
	if err != nil {
		return "", err
	}
	if created.ID == "" || created.URL == "" || (g.testMode && created.Livemode) ||
		created.Metadata["tm2_membership_purchase"] != purchaseID ||
		created.AmountTotal != purchase.AmountMinor || string(created.Currency) != currency ||
		created.Mode != stripe.CheckoutSessionModePayment {
		return "", errors.New("Stripe membership checkout response did not match the purchase")
	}
	return created.URL, nil
}
