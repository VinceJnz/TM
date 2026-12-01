package parallelbooking

import (
	"api-server/v2/modelMethods/paymentLedger"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

const inventoryAttemptColumns = `id,reservation_id AS booking_id,amount_minor,
 email,return_url,expires_at,session_id,checkout_url,state`

type InventoryAttempt struct {
	paymentLedger.Attempt
	Return string `db:"return_url"`
}

var ErrInventoryCheckout = errors.New("inventory checkout unavailable")
var ErrInventoryPayment = errors.New("provider payment does not match the inventory quote")

func (s Store) PrepareInventoryCheckout(ctx context.Context, id, owner int, email, returnURL string) (InventoryAttempt, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return InventoryAttempt{}, err
	}
	defer tx.Rollback()
	var item Reservation
	err = tx.GetContext(ctx, &item, s.query(`SELECT `+reservationColumns+` FROM booking_v2.at_booking_orders WHERE id=$1 AND owner_id=$2 FOR UPDATE`), id, owner)
	if err != nil {
		return InventoryAttempt{}, err
	}
	var attempt InventoryAttempt
	if item.Status == "pending_payment" {
		err = tx.GetContext(ctx, &attempt, s.query(`SELECT `+inventoryAttemptColumns+` FROM booking_v2.at_reservation_checkout
  WHERE reservation_id=$1 AND state='open'`), id)
		attempt.Title = "Trip Manager booking"
		attempt.Description = item.InventoryName + " - " + item.VariantName
		attempt.ReturnURL = attempt.Return
		return attempt, err
	}
	if item.Status != "draft" || item.TotalMinor <= 0 || item.TotalMinor > 99999999 || !time.Now().Before(item.ExpiresAt) {
		return InventoryAttempt{}, ErrInventoryCheckout
	}
	if err = s.holdForFulfillment(ctx, tx, item); err != nil {
		return InventoryAttempt{}, err
	}
	if err = s.takeInventoryVoucher(ctx, tx, item, "held"); err != nil {
		return InventoryAttempt{}, err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return InventoryAttempt{}, err
	}
	if err = tx.GetContext(ctx, &attempt, s.query(`INSERT INTO booking_v2.at_reservation_checkout
 (id,reservation_id,amount_minor,email,return_url,expires_at)
 VALUES($1,$2,$3,$4,$5,date_trunc('second',CURRENT_TIMESTAMP+interval '35 minutes')) RETURNING `+inventoryAttemptColumns),
		"v2-"+hex.EncodeToString(nonce[:]), item.ID, item.TotalMinor, email, returnURL); err != nil {
		return InventoryAttempt{}, err
	}
	if _, err = tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_booking_orders SET status='pending_payment' WHERE id=$1`), id); err != nil {
		return InventoryAttempt{}, err
	}
	attempt.Title = "Trip Manager booking"
	attempt.Description = item.InventoryName + " - " + item.VariantName
	attempt.ReturnURL = attempt.Return
	return attempt, tx.Commit()
}

func (s Store) InventoryCheckout(ctx context.Context, id, owner int) (InventoryAttempt, error) {
	var attempt InventoryAttempt
	err := s.DB.GetContext(ctx, &attempt, s.query(`SELECT c.id,c.reservation_id AS booking_id,c.amount_minor,c.email,c.return_url,
 c.expires_at,c.session_id,c.checkout_url,c.state FROM booking_v2.at_reservation_checkout c
 JOIN booking_v2.at_booking_orders r ON r.id=c.reservation_id WHERE r.id=$1 AND r.owner_id=$2`), id, owner)
	return attempt, err
}

func (s Store) AttachInventoryCheckout(ctx context.Context, attemptID, sessionID, url string) error {
	var id string
	return s.DB.GetContext(ctx, &id, s.query(`UPDATE booking_v2.at_reservation_checkout SET session_id=$2,checkout_url=$3
 WHERE id=$1 AND state IN ('open','paid') AND (session_id IS NULL OR session_id=$2) RETURNING id`), attemptID, sessionID, url)
}

func (s Store) RecordInventoryPayment(ctx context.Context, attemptID, sessionID, eventID, currency string, amount int64, paidAt time.Time) error {
	if sessionID == "" || eventID == "" || currency != "nzd" || paidAt.IsZero() {
		return ErrInventoryPayment
	}
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var attempt InventoryAttempt
	if err = tx.GetContext(ctx, &attempt, s.query(`SELECT `+inventoryAttemptColumns+` FROM booking_v2.at_reservation_checkout WHERE id=$1 FOR UPDATE`), attemptID); err != nil {
		return err
	}
	if amount != attempt.Amount || (attempt.SessionID.Valid && attempt.SessionID.String != sessionID) {
		return ErrInventoryPayment
	}
	if attempt.State == "paid" {
		return nil
	}
	if attempt.State != "open" {
		return ErrInventoryCheckout
	}
	if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_reservation_payments
 (checkout_id,session_id,event_id,amount_minor,currency,paid_at) VALUES($1,$2,$3,$4,$5,$6)`), attemptID, sessionID, eventID, amount, currency, paidAt); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_reservation_checkout SET session_id=$2,state='paid' WHERE id=$1`), attemptID, sessionID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_booking_orders SET status='confirmed'
 WHERE id=$1 AND status='pending_payment'`), attempt.BookingID)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return ErrInventoryCheckout
	}
	if err = s.settleInventoryVoucher(ctx, tx, attempt.BookingID, "redeemed"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s Store) ExpireInventoryCheckout(ctx context.Context, attemptID, sessionID string) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int
	err = tx.GetContext(ctx, &id, s.query(`UPDATE booking_v2.at_reservation_checkout SET state='expired',session_id=NULLIF($2,'')
 WHERE id=$1 AND state='open' AND (session_id IS NULL OR session_id=$2) RETURNING reservation_id`), attemptID, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInventoryCheckout
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_booking_orders SET status='cancelled' WHERE id=$1 AND status='pending_payment'`), id); err != nil {
		return err
	}
	if err = s.settleInventoryVoucher(ctx, tx, id, "released"); err != nil {
		return err
	}
	if err = s.releaseTripEntry(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

type DueInventoryCheckout struct {
	ID      int
	OwnerID int `db:"owner_id"`
}

func (s Store) DueInventoryCheckouts(ctx context.Context) ([]DueInventoryCheckout, error) {
	items := []DueInventoryCheckout{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT r.id,r.owner_id
 FROM booking_v2.at_reservation_checkout c JOIN booking_v2.at_booking_orders r ON r.id=c.reservation_id
 WHERE c.state='open' AND c.expires_at<=CURRENT_TIMESTAMP AND c.reconcile_after<=CURRENT_TIMESTAMP
 ORDER BY c.reconcile_after,c.expires_at,c.id LIMIT 25`))
	return items, err
}

func (s Store) DeferInventoryReconciliation(ctx context.Context, id int) error {
	_, err := s.DB.ExecContext(ctx, s.query(`UPDATE booking_v2.at_reservation_checkout SET reconcile_after=CURRENT_TIMESTAMP+interval '5 minutes'
 WHERE reservation_id=$1 AND state='open'`), id)
	return err
}

type OpenOrderCheckout struct {
	ReservationID int    `json:"reservation_id" db:"reservation_id"`
	Buyer         string `json:"buyer"`
	Product       string `json:"product"`
	AmountMinor   int64  `json:"amount_minor" db:"amount_minor"`
	Overdue       bool   `json:"overdue"`
	HasSession    bool   `json:"has_session" db:"has_session"`
}

func (s Store) OpenOrderCheckouts(ctx context.Context) ([]OpenOrderCheckout, error) {
	items := []OpenOrderCheckout{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT r.id AS reservation_id,u.name AS buyer,r.inventory_name AS product,
 c.amount_minor,c.expires_at<=CURRENT_TIMESTAMP AS overdue,c.session_id IS NOT NULL AS has_session
 FROM booking_v2.at_reservation_checkout c JOIN booking_v2.at_booking_orders r ON r.id=c.reservation_id
 JOIN st_users u ON u.id=r.owner_id WHERE c.state='open'
 ORDER BY c.expires_at,c.id LIMIT 100`))
	return items, err
}

func (s Store) OpenOrderCheckoutOwner(ctx context.Context, id int) (int, error) {
	var owner int
	err := s.DB.GetContext(ctx, &owner, s.query(`SELECT r.owner_id FROM booking_v2.at_booking_orders r
 JOIN booking_v2.at_reservation_checkout c ON c.reservation_id=r.id
 WHERE r.id=$1 AND c.state='open'`), id)
	return owner, err
}
