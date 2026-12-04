package tm2checkout

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"api-server/v2/app/services/checkout"
	"api-server/v2/modelMethods/tm2bookings"
	"api-server/v2/modelMethods/tm2cycles"
)

type RecoveryProvider interface {
	LookupTM2Checkout(context.Context, tm2bookings.RecoveryAttempt) (*checkout.Session, error)
}

func RunCheckoutRecovery(ctx context.Context, store tm2bookings.Store, provider RecoveryProvider, membership bool) {
	runTM2Queue(ctx, "TM2 checkout recovery deferred", func(job context.Context) (bool, error) {
		attempt, err := store.ClaimCheckoutRecovery(job, membership)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return true, recoverCheckout(job, store, provider, attempt, time.Now())
	})
}

func runTM2Queue(ctx context.Context, failure string, reconcile func(context.Context) (bool, error)) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		for count := 0; count < 10 && ctx.Err() == nil; count++ {
			job, cancel := context.WithTimeout(ctx, 20*time.Second)
			found, err := reconcile(job)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Print(failure)
			}
			if !found {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func recoverCheckout(ctx context.Context, store tm2bookings.Store, provider RecoveryProvider, attempt tm2bookings.RecoveryAttempt, now time.Time) error {
	found, err := provider.LookupTM2Checkout(ctx, attempt)
	if err != nil {
		return err
	}
	if found == nil {
		if attempt.SessionID == "" && !now.Before(attempt.ExpiresAt.Add(5*time.Minute)) {
			return store.CloseUncreatedCheckout(ctx, attempt)
		}
		return nil
	}
	membership := tm2cycles.Store{DB: store.DB}
	switch {
	case found.State == "expired":
		if attempt.Membership {
			return membership.ExpireCheckout(ctx, attempt.ID, found.ID, now)
		}
		return store.ExpireCheckout(ctx, attempt.ID, found.ID, now)
	case found.State == "complete" && found.Paid && !found.PaidAt.IsZero():
		var settled bool
		if attempt.Membership {
			settled, err = membership.FinalizeCheckout(ctx, attempt.ID, found.ID, found.Amount, found.Currency, found.PaidAt)
		} else {
			settled, err = store.SettleCheckout(ctx, attempt.ID, found.ID, found.Amount, found.Currency, found.PaidAt)
		}
		if err == nil && !settled {
			return errors.New("TM2 payment could not be matched to the frozen purchase")
		}
		return err
	case found.State == "open" && attempt.SessionID == "":
		if attempt.Membership {
			_, err = membership.AttachCheckout(ctx, attempt.ID, found.ID)
		} else {
			_, err = store.AttachCheckout(ctx, attempt.ID, found.ID)
		}
		return err
	case found.State == "open":
		return nil
	default:
		return errors.New("TM2 payment result is awaiting verification")
	}
}
