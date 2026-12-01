package parallelbooking

import (
	"api-server/v2/modelMethods/paymentLedger"
	"context"
	"errors"
)

type InventoryPayment struct {
	ReservationID int    `json:"reservation_id" db:"reservation_id"`
	InventoryName string `json:"inventory_name" db:"inventory_name"`
	Guest         string `json:"guest"`
	AmountMinor   int64  `json:"amount_minor" db:"amount_minor"`
	RefundedMinor int64  `json:"refunded_minor" db:"refunded_minor"`
}

var ErrInventoryRefund = errors.New("refund does not match the inventory payment")

func (s Store) InventoryPayments(ctx context.Context) ([]InventoryPayment, error) {
	items := []InventoryPayment{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT r.id AS reservation_id,r.inventory_name,u.name AS guest,p.amount_minor,r.refunded_minor
 FROM booking_v2.at_reservation_payments p JOIN booking_v2.at_reservation_checkout c ON c.id=p.checkout_id
 JOIN booking_v2.at_booking_orders r ON r.id=c.reservation_id JOIN st_users u ON u.id=r.owner_id
 ORDER BY p.paid_at DESC,r.id DESC LIMIT 100`))
	return items, err
}

func (s Store) PaidInventorySession(ctx context.Context, reservation int) (string, error) {
	var session string
	err := s.DB.GetContext(ctx, &session, s.query(`SELECT p.session_id FROM booking_v2.at_reservation_checkout c
 JOIN booking_v2.at_reservation_payments p ON p.checkout_id=c.id WHERE c.reservation_id=$1`), reservation)
	return session, err
}

func (s Store) RecordInventoryRefund(ctx context.Context, reservation, actor int, refund paymentLedger.ProviderRefund) error {
	if refund.ID == "" || refund.SessionID == "" || refund.Currency != "nzd" || refund.Amount <= 0 || refund.Status != "succeeded" {
		return ErrInventoryRefund
	}
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var paid struct {
		CheckoutID    string `db:"checkout_id"`
		AmountMinor   int64  `db:"amount_minor"`
		RefundedMinor int64  `db:"refunded_minor"`
	}
	err = tx.GetContext(ctx, &paid, s.query(`SELECT p.checkout_id,p.amount_minor,r.refunded_minor
 FROM booking_v2.at_booking_orders r JOIN booking_v2.at_reservation_checkout c ON c.reservation_id=r.id
 JOIN booking_v2.at_reservation_payments p ON p.checkout_id=c.id
 WHERE r.id=$1 AND p.session_id=$2 FOR UPDATE OF r`), reservation, refund.SessionID)
	if err != nil {
		return err
	}
	var existing struct {
		CheckoutID  string `db:"checkout_id"`
		AmountMinor int64  `db:"amount_minor"`
	}
	err = tx.GetContext(ctx, &existing, s.query(`SELECT checkout_id,amount_minor FROM booking_v2.at_reservation_refunds WHERE provider_id=$1`), refund.ID)
	if err == nil {
		if existing.CheckoutID == paid.CheckoutID && existing.AmountMinor == refund.Amount {
			return nil
		}
		return ErrInventoryRefund
	}
	if !errors.Is(err, ErrUnavailable) {
		return err
	}
	if refund.Amount > paid.AmountMinor-paid.RefundedMinor {
		return ErrInventoryRefund
	}
	if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_reservation_refunds(provider_id,checkout_id,amount_minor,actor_id)
 VALUES($1,$2,$3,$4)`), refund.ID, paid.CheckoutID, refund.Amount, actor); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_booking_orders SET refunded_minor=$2,
 status=CASE WHEN $2=total_minor THEN 'cancelled' ELSE status END WHERE id=$1`), reservation, paid.RefundedMinor+refund.Amount); err != nil {
		return err
	}
	if paid.RefundedMinor+refund.Amount == paid.AmountMinor {
		if err = s.releaseTripEntry(ctx, tx, reservation); err != nil {
			return err
		}
	}
	return tx.Commit()
}
