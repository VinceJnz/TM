package tm2bookings

import (
	"context"
	"time"
)

type RecoveryAttempt struct {
	ID          int64     `db:"id"`
	StartedAt   time.Time `db:"started_at"`
	ExpiresAt   time.Time `db:"expires_at"`
	AmountMinor int64     `db:"amount_minor"`
	Currency    string    `db:"currency"`
	SessionID   string    `db:"provider_session_id"`
	Membership  bool
}

func (s Store) ClaimCheckoutRecovery(ctx context.Context, membership bool) (RecoveryAttempt, error) {
	attempt := RecoveryAttempt{Membership: membership}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &attempt, `SELECT id,started_at,expires_at,amount_minor,currency,provider_session_id
			FROM `+ns+`.claim_checkout_recovery($1)`, membership)
	}
	return attempt, err
}

func (s Store) CloseUncreatedCheckout(ctx context.Context, attempt RecoveryAttempt) error {
	ns, err := s.namespace(ctx)
	if err == nil {
		_, err = s.DB.ExecContext(ctx, "SELECT "+ns+".close_uncreated_checkout($1,$2)", attempt.ID, attempt.Membership)
	}
	return err
}
