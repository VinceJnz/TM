package inventorycheckout

import (
	"api-server/v2/app/services/checkout"
	"api-server/v2/modelMethods/parallelbooking"
	"context"
	"time"
)

type Service struct {
	Store    parallelbooking.Store
	Provider checkout.Provider
}

func (s Service) Start(ctx context.Context, id, owner int, email, returnURL string) (string, error) {
	attempt, err := s.Store.PrepareInventoryCheckout(ctx, id, owner, email, returnURL)
	if err != nil {
		return "", err
	}
	if !time.Now().Before(attempt.Expires) {
		return "", parallelbooking.ErrInventoryCheckout
	}
	if attempt.URL.Valid {
		return attempt.URL.String, nil
	}
	session, err := s.Provider.Create(ctx, attempt.Attempt)
	if err != nil {
		return "", err
	}
	if err = validate(attempt, session); err != nil {
		return "", err
	}
	if session.URL == "" {
		return "", parallelbooking.ErrInventoryCheckout
	}
	if err = s.Store.AttachInventoryCheckout(ctx, attempt.ID, session.ID, session.URL); err != nil {
		return "", err
	}
	return session.URL, nil
}

func validate(attempt parallelbooking.InventoryAttempt, session checkout.Session) error {
	if session.ID == "" || session.AttemptID != attempt.ID || session.Currency != "nzd" ||
		session.Mode != "payment" || session.Amount != attempt.Amount || (attempt.SessionID.Valid && attempt.SessionID.String != session.ID) {
		return parallelbooking.ErrInventoryPayment
	}
	return nil
}

func (s Service) Reconcile(ctx context.Context, id, owner int) (string, error) {
	attempt, err := s.Store.InventoryCheckout(ctx, id, owner)
	if err != nil {
		return "", err
	}
	if attempt.State != "open" {
		return attempt.State, nil
	}
	sessions, err := s.Provider.Lookup(ctx, attempt.Attempt)
	if err != nil {
		return "", err
	}
	if len(sessions) > 1 {
		return "", parallelbooking.ErrInventoryPayment
	}
	if len(sessions) == 0 {
		if attempt.SessionID.Valid || time.Now().Before(attempt.Expires.Add(15*time.Minute)) {
			return "open", nil
		}
		return "expired", s.Store.ExpireInventoryCheckout(ctx, attempt.ID, "")
	}
	session := sessions[0]
	if err = validate(attempt, session); err != nil {
		return "", err
	}
	switch {
	case session.Paid && session.State == "complete" && !session.PaidAt.IsZero():
		return "paid", s.Finalize(ctx, "reconcile:"+session.ID, session, session.PaidAt)
	case !session.Paid && session.State == "expired":
		return "expired", s.Store.ExpireInventoryCheckout(ctx, attempt.ID, session.ID)
	default:
		return "open", nil
	}
}

func (s Service) Finalize(ctx context.Context, eventID string, session checkout.Session, paidAt time.Time) error {
	if !session.Paid || session.State != "complete" || session.Mode != "payment" {
		return parallelbooking.ErrInventoryPayment
	}
	return s.Store.RecordInventoryPayment(ctx, session.AttemptID, session.ID, eventID, session.Currency, session.Amount, paidAt)
}
