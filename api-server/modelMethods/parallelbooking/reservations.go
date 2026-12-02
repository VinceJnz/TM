package parallelbooking

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
)

const reservationColumns = `id,owner_id,COALESCE(inventory_id,0) AS inventory_id,COALESCE(variant_id,0) AS variant_id,allocation_id,trip_id,membership_plan_id,trip_entry,
 arrival::text AS arrival,COALESCE(departure::text,'') AS departure,units,inventory_name,variant_name,charging_unit,
 total_minor,voucher_id,discount_minor,refunded_minor,status,expires_at`

type ReservationRequest struct {
	VoucherCode  string `json:"voucher_code,omitempty" db:"-"`
	InventoryID  int    `json:"inventory_id" db:"inventory_id"`
	VariantID    int    `json:"variant_id" db:"variant_id"`
	AllocationID *int   `json:"allocation_id,omitempty" db:"allocation_id"`
	TripID       *int   `json:"trip_id,omitempty" db:"trip_id"`
	Arrival      string `json:"arrival"`
	Departure    string `json:"departure"`
	Units        int    `json:"units"`
}

type Reservation struct {
	TripEntry        bool  `json:"trip_entry" db:"trip_entry"`
	MembershipPlanID *int  `json:"membership_plan_id,omitempty" db:"membership_plan_id"`
	RefundedMinor    int64 `json:"refunded_minor" db:"refunded_minor"`
	VoucherID        *int  `json:"-" db:"voucher_id"`
	DiscountMinor    int64 `json:"discount_minor" db:"discount_minor"`
	ReservationRequest
	ID            int       `json:"id"`
	OwnerID       int       `json:"-" db:"owner_id"`
	InventoryName string    `json:"inventory_name" db:"inventory_name"`
	VariantName   string    `json:"variant_name" db:"variant_name"`
	ChargingUnit  string    `json:"charging_unit" db:"charging_unit"`
	TotalMinor    int64     `json:"total_minor" db:"total_minor"`
	Status        string    `json:"status"`
	ExpiresAt     time.Time `json:"expires_at" db:"expires_at"`
}

type reservationVariant struct {
	InventoryName string `db:"inventory_name"`
	VariantName   string `db:"variant_name"`
	ChargingUnit  string `db:"charging_unit"`
	Kind          string
	Units         int
	Retired       bool
}

type quoteLine struct {
	ChargeOn string        `db:"charge_on"`
	Price    sql.NullInt64 `db:"price"`
}

var ErrReservationCapacity = errors.New("insufficient available stock")
var ErrReservationClosed = errors.New("reservation is no longer open")
var ErrPaymentRequired = errors.New("this reservation requires payment")
var ErrPriceMissing = errors.New("no price covers one or more booking dates")

func (s Store) ListReservations(ctx context.Context, owner int) ([]Reservation, error) {
	items := []Reservation{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT `+reservationColumns+` FROM booking_v2.at_booking_orders
 WHERE owner_id=$1 AND membership_plan_id IS NULL ORDER BY id DESC LIMIT 100`), owner)
	return items, err
}

func (s Store) MemberAllocations(ctx context.Context, owner int) ([]Allocation, error) {
	items := []Allocation{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT a.id,a.inventory_id,a.trip_id,t.title AS trip_title,
 a.arrival::text AS arrival,a.departure::text AS departure,a.beds
 FROM booking_v2.at_lodge_allocations a JOIN booking_v2.at_trips t ON t.id=a.trip_id
 WHERE a.released_at IS NULL AND a.departure>(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date AND EXISTS(
 SELECT 1 FROM booking_v2.at_trip_attendance p WHERE p.trip_id=a.trip_id AND p.user_id=$1 AND (p.order_id IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_booking_orders order_paid WHERE order_paid.id=p.order_id AND order_paid.status='confirmed')))
 ORDER BY a.arrival,a.id LIMIT 100`), owner)
	return items, err
}

func (s Store) eligibleVariant(ctx context.Context, tx *sqlx.Tx, request ReservationRequest, owner int) (reservationVariant, error) {
	var item reservationVariant
	err := tx.GetContext(ctx, &item, s.query(`SELECT i.name AS inventory_name,v.name AS variant_name,v.charging_unit,i.kind,i.units,i.retired
 FROM booking_v2.at_inventory_variants v JOIN booking_v2.at_inventory i ON i.id=v.inventory_id
 WHERE i.id=$1 AND v.id=$2 AND $4::date>=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date
 AND EXISTS(SELECT 1 FROM st_users u LEFT JOIN et_member_status m ON m.id=u.member_status_id
  WHERE u.id=$3 AND (NOT v.member_only OR lower(trim(m.status)) IN ('member','ttc member') OR EXISTS(
    SELECT 1 FROM booking_v2.at_membership_order_people mp JOIN booking_v2.at_booking_orders mo ON mo.id=mp.order_id
    WHERE mp.person_id=u.id AND mo.status='confirmed' AND mo.arrival<=$4::date
    AND (mo.departure IS NULL OR mo.departure>=$5::date)))
    AND (v.member_status_id IS NULL OR u.member_status_id=v.member_status_id)
    AND (v.age_group_id IS NULL OR u.user_age_group_id=v.age_group_id))
 AND (v.season_id IS NULL OR EXISTS(
  SELECT 1 FROM et_seasons e WHERE e.id=v.season_id AND e.start_day BETWEEN 1 AND 365 AND e.length BETWEEN 1 AND 365
  AND NOT EXISTS(
   SELECT 1 FROM generate_series($4::date::timestamp,($5::date-1)::timestamp,interval '1 day') AS d(day)
   WHERE (EXTRACT(DOY FROM make_date(2001,EXTRACT(MONTH FROM d.day)::integer,
     CASE WHEN EXTRACT(MONTH FROM d.day)=2 THEN LEAST(28,EXTRACT(DAY FROM d.day)::integer)
          ELSE EXTRACT(DAY FROM d.day)::integer END))::integer-e.start_day+365)%365>=e.length
  )))`), request.InventoryID, request.VariantID, owner, request.Arrival, request.Departure)
	return item, err
}

func (s Store) checkStock(ctx context.Context, tx *sqlx.Tx, item Reservation, variant reservationVariant) error {
	capacity := variant.Units
	if item.AllocationID != nil {
		err := tx.GetContext(ctx, &capacity, s.query(`SELECT a.beds FROM booking_v2.at_lodge_allocations a
   WHERE a.id=$1 AND a.inventory_id=$2 AND a.released_at IS NULL AND $4::date>=a.arrival AND $5::date<=a.departure
   AND a.trip_id=$6 AND EXISTS(SELECT 1 FROM booking_v2.at_trip_attendance p WHERE p.trip_id=a.trip_id AND p.user_id=$3 AND (p.order_id IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_booking_orders order_paid WHERE order_paid.id=p.order_id AND order_paid.status='confirmed')))`),
			item.AllocationID, item.InventoryID, item.OwnerID, item.Arrival, item.Departure, item.TripID)
		if err != nil {
			return err
		}
	}
	var peak int
	err := tx.GetContext(ctx, &peak, s.query(`SELECT COALESCE(max(booked+allocated),0) FROM (
 SELECT
 (SELECT COALESCE(sum(r.units),0) FROM booking_v2.at_booking_orders r
  WHERE r.inventory_id=$1 AND (r.allocation_id IS NOT DISTINCT FROM $4::integer OR ($4::integer IS NULL AND EXISTS(SELECT 1 FROM booking_v2.at_lodge_allocations closed WHERE closed.id=r.allocation_id AND closed.released_at IS NOT NULL)))
    AND r.arrival<=$2::date+n.day AND r.departure>$2::date+n.day
    AND r.status IN ('confirmed','pending_payment')) AS booked,
 (SELECT COALESCE(sum(a.beds),0) FROM booking_v2.at_lodge_allocations a
  WHERE $4::integer IS NULL AND a.inventory_id=$1 AND a.released_at IS NULL AND a.arrival<=$2::date+n.day AND a.departure>$2::date+n.day) AS allocated
 FROM generate_series(0,$3::date-$2::date-1) n(day)
 ) daily`), item.InventoryID, item.Arrival, item.Departure, item.AllocationID)
	if err != nil {
		return err
	}
	if peak+item.Units > capacity {
		return ErrReservationCapacity
	}
	return nil
}

func (s Store) QuoteInventory(ctx context.Context, owner int, request ReservationRequest) (Reservation, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return Reservation{}, err
	}
	defer tx.Rollback()
	variant, err := s.eligibleVariant(ctx, tx, request, owner)
	if err != nil {
		return Reservation{}, err
	}
	if variant.Retired {
		return Reservation{}, ErrUnavailable
	}
	if (variant.Kind == "equipment" && request.AllocationID != nil) ||
		(variant.Kind == "lodge" && (request.Units != 1 || (request.AllocationID == nil) != (request.TripID == nil))) {
		return Reservation{}, ErrUnavailable
	}
	if variant.Kind == "equipment" && request.TripID != nil {
		var allowed bool
		err = tx.GetContext(ctx, &allowed, s.query(`SELECT EXISTS(SELECT 1 FROM booking_v2.at_trip_attendance WHERE trip_id=$1 AND user_id=$2 AND (order_id IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_booking_orders order_paid WHERE order_paid.id=order_id AND order_paid.status='confirmed')))`), request.TripID, owner)
		if err != nil {
			return Reservation{}, err
		}
		if !allowed {
			return Reservation{}, ErrUnavailable
		}
	}
	item := Reservation{ReservationRequest: request, OwnerID: owner, InventoryName: variant.InventoryName, VariantName: variant.VariantName, ChargingUnit: variant.ChargingUnit}
	if err = s.checkStock(ctx, tx, item, variant); err != nil {
		return Reservation{}, err
	}
	step := 1
	if item.ChargingUnit == "week" {
		step = 7
	}
	var lines []quoteLine
	err = tx.SelectContext(ctx, &lines, s.query(`SELECT ($2::date+d.day)::text AS charge_on,
 (SELECT p.amount_minor FROM booking_v2.at_inventory_variant_prices p
 WHERE p.variant_id=$1 AND p.effective_on<=$2::date+d.day ORDER BY p.effective_on DESC LIMIT 1) AS price
 FROM generate_series(0,$3::date-$2::date-1,$4) d(day) ORDER BY d.day`), item.VariantID, item.Arrival, item.Departure, step)
	if err != nil {
		return Reservation{}, err
	}
	if len(lines) == 0 {
		return Reservation{}, ErrPriceMissing
	}
	for _, line := range lines {
		if !line.Price.Valid {
			return Reservation{}, ErrPriceMissing
		}
		item.TotalMinor += line.Price.Int64 * int64(item.Units)
	}
	if err = s.applyInventoryVoucher(ctx, tx, &item, request.VoucherCode); err != nil {
		return Reservation{}, err
	}
	item.VoucherCode = ""
	err = tx.QueryRowContext(ctx, s.query(`INSERT INTO booking_v2.at_booking_orders
 (owner_id,inventory_id,variant_id,allocation_id,trip_id,arrival,departure,units,inventory_name,variant_name,charging_unit,total_minor,voucher_id,discount_minor)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id,status,expires_at`), owner, item.InventoryID, item.VariantID, item.AllocationID, item.TripID, item.Arrival, item.Departure, item.Units, item.InventoryName, item.VariantName, item.ChargingUnit, item.TotalMinor, item.VoucherID, item.DiscountMinor).Scan(&item.ID, &item.Status, &item.ExpiresAt)
	if err != nil {
		return Reservation{}, err
	}
	for _, line := range lines {
		if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_inventory_quote_lines(reservation_id,charge_on,unit_price_minor) VALUES($1,$2,$3)`), item.ID, line.ChargeOn, line.Price.Int64); err != nil {
			return Reservation{}, err
		}
	}
	return item, tx.Commit()
}

func (s Store) ConfirmFreeReservation(ctx context.Context, id, owner int) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var item Reservation
	err = tx.GetContext(ctx, &item, s.query(`SELECT `+reservationColumns+` FROM booking_v2.at_booking_orders WHERE id=$1 AND owner_id=$2 FOR UPDATE`), id, owner)
	if err != nil {
		return err
	}
	if item.Status == "confirmed" {
		return nil
	}
	if item.Status != "draft" || !time.Now().Before(item.ExpiresAt) {
		return ErrReservationClosed
	}
	if item.TotalMinor != 0 {
		return ErrPaymentRequired
	}
	if err = s.holdForFulfillment(ctx, tx, item); err != nil {
		return err
	}
	if err = s.takeInventoryVoucher(ctx, tx, item, "redeemed"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_booking_orders SET status='confirmed' WHERE id=$1`), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s Store) CancelReservation(ctx context.Context, id, owner int) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_booking_orders SET status='cancelled'
 WHERE id=$1 AND owner_id=$2 AND (status IN ('draft','awaiting_approval','cancelled') OR (status='confirmed' AND total_minor=0))`), id, owner)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrReservationClosed
	}
	if err = s.releaseTripEntry(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

type QuoteLine struct {
	ChargeOn       string `json:"charge_on" db:"charge_on"`
	UnitPriceMinor int64  `json:"unit_price_minor" db:"unit_price_minor"`
}

func (s Store) InventoryQuoteLines(ctx context.Context, reservation, owner int) ([]QuoteLine, error) {
	lines := []QuoteLine{}
	err := s.DB.SelectContext(ctx, &lines, s.query(`SELECT q.charge_on::text AS charge_on,q.unit_price_minor
 FROM booking_v2.at_inventory_quote_lines q JOIN booking_v2.at_booking_orders r ON r.id=q.reservation_id
 WHERE r.id=$1 AND r.owner_id=$2 ORDER BY q.charge_on`), reservation, owner)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, ErrUnavailable
	}
	return lines, nil
}

func (s Store) holdForFulfillment(ctx context.Context, tx *sqlx.Tx, item Reservation) error {
	if item.TripEntry {
		return s.holdTripEntry(ctx, tx, item)
	}
	if item.MembershipPlanID != nil {
		return s.checkMembershipOrder(ctx, tx, item, true)
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),$2)`, s.Schema+":inventory", item.InventoryID); err != nil {
		return err
	}
	variant, err := s.eligibleVariant(ctx, tx, item.ReservationRequest, item.OwnerID)
	if err != nil {
		return err
	}
	return s.checkStock(ctx, tx, item, variant)
}
