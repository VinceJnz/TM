package inventorycheckout

import (
	"api-server/v2/app/services/checkout"
	"api-server/v2/modelMethods/parallelbooking"
	"context"
)

func ConfirmRefund(ctx context.Context, store parallelbooking.Store, provider checkout.RefundProvider, reservation, actor int, refundID string) error {
	session, err := store.PaidInventorySession(ctx, reservation)
	if err != nil {
		return err
	}
	refund, err := provider.LookupRefund(ctx, session, refundID)
	if err != nil {
		return err
	}
	if refund.ID != refundID || refund.SessionID != session {
		return parallelbooking.ErrInventoryRefund
	}
	return store.RecordInventoryRefund(ctx, reservation, actor, refund)
}
