package tm2bookings

import (
	"context"
	"database/sql"
	"time"
)

type PaymentAttempt struct {
	Result          string         `db:"result"`
	ID              sql.NullInt64  `db:"payment_attempt_id"`
	AmountMinor     sql.NullInt64  `db:"amount_minor"`
	Currency        sql.NullString `db:"currency"`
	CheckoutEmail   sql.NullString `db:"checkout_email"`
	CheckoutExpires sql.NullTime   `db:"checkout_expires_at"`
}

func (s Store) PrepareCheckout(ctx context.Context, owner, booking int, amount int64, currency string, now time.Time) (PaymentAttempt, error) {
	var attempt PaymentAttempt
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &attempt, "SELECT * FROM "+ns+".prepare_booking_checkout($1,$2,$3,$4,$5)",
			booking, owner, amount, currency, now)
	}
	return attempt, err
}

func (s Store) AttachCheckout(ctx context.Context, attemptID int64, sessionID string) (bool, error) {
	var attached sql.NullBool
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &attached, "SELECT "+ns+".attach_booking_checkout($1,$2)", attemptID, sessionID)
	}
	return attached.Bool, err
}

func (s Store) SettleCheckout(ctx context.Context, attemptID int64, sessionID string, amount int64, currency string, paidAt time.Time) (bool, error) {
	var settled bool
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &settled, "SELECT "+ns+".settle_booking_checkout($1,$2,$3,$4,$5)",
			attemptID, sessionID, amount, currency, paidAt)
	}
	return settled, err
}

func (s Store) ExpireCheckout(ctx context.Context, attemptID int64, sessionID string, when time.Time) error {
	ns, err := s.namespace(ctx)
	if err == nil {
		_, err = s.DB.ExecContext(ctx, "SELECT "+ns+".expire_booking_checkout($1,$2,$3)", attemptID, sessionID, when)
	}
	return err
}
