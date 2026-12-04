package tm2checkout

import (
	"context"
	"database/sql"
	"time"

	"api-server/v2/modelMethods/tm2cycles"
)

type MembershipProvider interface {
	CreateMembershipCheckout(context.Context, tm2cycles.Purchase) (sessionID, checkoutURL string, err error)
}

type MembershipService struct {
	Store    tm2cycles.Store
	Provider MembershipProvider
}

func (s MembershipService) Start(ctx context.Context, owner int, input tm2cycles.PurchaseRequest) (Result, error) {
	if input.Currency == "NZD" && input.AmountMinor > 0 && input.AmountMinor < 50 {
		id, err := s.Store.StartManualPayment(ctx, owner, input)
		if err != nil {
			return Result{}, err
		}
		if !id.Valid {
			return Result{}, sql.ErrNoRows
		}
		return Result{State: "manual", ManualPaymentID: id.Int64}, nil
	}
	if input.AmountMinor > 0 && s.Provider == nil {
		return Result{}, ErrPaymentUnavailable
	}
	now := time.Now().Truncate(time.Second)
	if input.AmountMinor == 0 {
		settled, err := s.Store.CompleteFreeCheckout(ctx, owner, input, now)
		if err != nil {
			return Result{}, err
		}
		if !settled {
			return Result{}, sql.ErrNoRows
		}
		return Result{State: "confirmed"}, nil
	}
	purchase, err := s.Store.StartCheckout(ctx, owner, input, now)
	if err != nil {
		return Result{}, err
	}
	sessionID, url, err := s.Provider.CreateMembershipCheckout(ctx, purchase)
	if err != nil {
		return Result{}, ErrPaymentUnavailable
	}
	attached, err := s.Store.AttachCheckout(ctx, purchase.ID, sessionID)
	if err != nil {
		return Result{}, err
	}
	if !attached {
		return Result{}, ErrPaymentUnavailable
	}
	return Result{State: "checkout", CheckoutURL: url}, nil
}
