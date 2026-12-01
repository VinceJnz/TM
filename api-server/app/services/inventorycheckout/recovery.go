package inventorycheckout

import (
	"context"
	"log"
	"time"
)

func (s Service) RunRecovery(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		s.recoverDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s Service) recoverDue(ctx context.Context) {
	items, err := s.Store.DueInventoryCheckouts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Print("inventory payment recovery could not list due checkouts")
		}
		return
	}
	for _, item := range items {
		if ctx.Err() != nil {
			return
		}
		if err := s.Store.DeferInventoryReconciliation(ctx, item.ID); err != nil {
			log.Printf("could not defer inventory payment recovery for reservation %d", item.ID)
			continue
		}
		attemptCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		_, err = s.Reconcile(attemptCtx, item.ID, item.OwnerID)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("inventory payment recovery failed for reservation %d", item.ID)
		}
	}
}
