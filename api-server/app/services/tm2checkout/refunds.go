package tm2checkout

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"api-server/v2/modelMethods/tm2bookings"
)

type RefundProvider interface {
	ReconcileTM2Refund(context.Context, tm2bookings.CancellationRefund) (providerID, state string, err error)
}

func RunCancellationRefunds(ctx context.Context, store tm2bookings.Store, provider RefundProvider) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		for count := 0; count < 10 && ctx.Err() == nil; count++ {
			job, cancel := context.WithTimeout(ctx, 20*time.Second)
			found, err := reconcileCancellationRefund(job, store, provider)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Print("TM2 cancellation refund deferred")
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

func reconcileCancellationRefund(ctx context.Context, store tm2bookings.Store, provider RefundProvider) (bool, error) {
	refund, err := store.ClaimRefund(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	providerID, state, err := provider.ReconcileTM2Refund(ctx, refund)
	if err != nil {
		return true, err
	}
	_, err = store.RecordRefund(ctx, refund.ID, providerID, state)
	return true, err
}
