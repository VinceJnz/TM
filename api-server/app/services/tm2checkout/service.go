package tm2checkout

import (
	"context"
	"errors"
	"time"

	"api-server/v2/modelMethods/tm2bookings"
)

type Provider interface {
	CreateTM2BookingCheckout(context.Context, tm2bookings.PaymentAttempt) (sessionID, checkoutURL string, err error)
}

type Service struct {
	Store    tm2bookings.Store
	Provider Provider
}

type Result struct {
	State           string `json:"state"`
	CheckoutURL     string `json:"checkout_url,omitempty"`
	ManualPaymentID int64  `json:"manual_payment_id,omitempty"`
}

var ErrPaymentUnavailable = errors.New("TM2 booking payment unavailable")

func (s Service) Start(ctx context.Context, owner, booking int, amount int64, currency string) (Result, error) {
	if amount > 0 && s.Provider == nil {
		return Result{}, ErrPaymentUnavailable
	}
	attempt, err := s.Store.PrepareCheckout(ctx, owner, booking, amount, currency, time.Now().Truncate(time.Second))
	if err != nil {
		return Result{}, err
	}
	if attempt.Result != "checkout" {
		return Result{State: attempt.Result}, nil
	}
	sessionID, url, err := s.Provider.CreateTM2BookingCheckout(ctx, attempt)
	if err != nil {
		return Result{}, ErrPaymentUnavailable
	}
	attached, err := s.Store.AttachCheckout(ctx, attempt.ID.Int64, sessionID)
	if err != nil {
		return Result{}, err
	}
	if !attached {
		return Result{}, ErrPaymentUnavailable
	}
	return Result{State: "checkout", CheckoutURL: url}, nil
}
