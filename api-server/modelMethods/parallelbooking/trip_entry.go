package parallelbooking

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type TripEntryVariant struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	AmountMinor int64  `json:"amount_minor" db:"amount_minor"`
}

type TripEntryRequest struct {
	VariantID    int    `json:"variant_id"`
	People       []int  `json:"participant_ids,omitempty"`
	Acknowledged bool   `json:"requirements_acknowledged"`
	VoucherCode  string `json:"voucher_code,omitempty"`
}

func (s Store) TripEntryVariants(ctx context.Context, trip int) ([]TripEntryVariant, error) {
	return s.tripEntryVariants(ctx, trip, false)
}

func (s Store) MemberTripEntryVariants(ctx context.Context, trip int) ([]TripEntryVariant, error) {
	return s.tripEntryVariants(ctx, trip, true)
}

func (s Store) tripEntryVariants(ctx context.Context, trip int, member bool) ([]TripEntryVariant, error) {
	items := []TripEntryVariant{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT v.id,v.name,COALESCE((SELECT p.amount_minor FROM booking_v2.at_trip_entry_prices p
 WHERE p.variant_id=v.id AND p.effective_on<=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date
 ORDER BY p.effective_on DESC LIMIT 1),v.amount_minor) AS amount_minor
 FROM booking_v2.at_trip_entry_variants v JOIN booking_v2.at_trips t ON t.id=v.trip_id
 WHERE v.trip_id=$1 AND (NOT $2 OR (t.published AND t.paid_entry AND t.start_date>=`+nzToday+`))
 ORDER BY lower(v.name),v.id LIMIT 100`), trip, member)
	return items, err
}

func (s Store) PublishTripEntry(ctx context.Context, trip, actor int, anyTrip bool, variant TripEntryVariant) (TripEntryVariant, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return variant, err
	}
	defer tx.Rollback()
	if err = s.lockTrip(ctx, tx, trip); err != nil {
		return variant, err
	}
	err = tx.GetContext(ctx, &variant, s.query(`INSERT INTO booking_v2.at_trip_entry_variants(trip_id,name,amount_minor)
 SELECT id,$4,$5 FROM booking_v2.at_trips WHERE id=$1 AND paid_entry AND ($3 OR leader_id=$2)
 ON CONFLICT DO NOTHING RETURNING id,name,amount_minor`), trip, actor, anyTrip, variant.Name, variant.AmountMinor)
	if err != nil {
		return variant, err
	}
	return variant, tx.Commit()
}

func (s Store) QuoteTripEntry(ctx context.Context, trip, booker int, request TripEntryRequest) (Reservation, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return Reservation{}, err
	}
	defer tx.Rollback()
	if err = s.lockTrip(ctx, tx, trip); err != nil {
		return Reservation{}, err
	}
	var admission struct {
		Name            string
		Title           string
		Arrival         string
		Departure       string
		Price           int64
		Approval        bool `db:"leader_approval"`
		Acknowledgement bool `db:"require_acknowledgement"`
	}
	err = tx.GetContext(ctx, &admission, s.query(`SELECT v.name,t.title,t.start_date::text AS arrival,(t.end_date+1)::text AS departure,
 COALESCE((SELECT p.amount_minor FROM booking_v2.at_trip_entry_prices p
 WHERE p.variant_id=v.id AND p.effective_on<=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date
 ORDER BY p.effective_on DESC LIMIT 1),v.amount_minor) AS price,t.require_acknowledgement,t.leader_approval FROM booking_v2.at_trips t
 JOIN booking_v2.at_trip_entry_variants v ON v.trip_id=t.id
 WHERE t.id=$1 AND v.id=$2 AND t.published AND t.paid_entry AND t.end_date-t.start_date<366
 AND t.start_date>=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date`), trip, request.VariantID)
	if err != nil {
		return Reservation{}, err
	}
	if admission.Acknowledgement && !request.Acknowledged {
		return Reservation{}, ErrAcknowledgement
	}
	people := request.People
	if len(people) == 0 {
		people = []int{booker}
	}
	var eligible int
	err = tx.GetContext(ctx, &eligible, `SELECT count(*) FROM st_users WHERE id=ANY($1::integer[]) AND (id=$2 OR user_account_hidden IS NOT TRUE)`, pq.Array(people), booker)
	if err != nil {
		return Reservation{}, err
	}
	if eligible != len(people) {
		return Reservation{}, ErrParticipants
	}
	item := Reservation{ReservationRequest: ReservationRequest{TripID: &trip, Arrival: admission.Arrival, Departure: admission.Departure, Units: len(people)},
		TripEntry: true, OwnerID: booker, InventoryName: admission.Title, VariantName: admission.Name, ChargingUnit: "entry", TotalMinor: admission.Price * int64(len(people))}
	if err = s.applyInventoryVoucher(ctx, tx, &item, request.VoucherCode); err != nil {
		return Reservation{}, err
	}
	state := "draft"
	if admission.Approval {
		state = "awaiting_approval"
	}
	err = tx.QueryRowContext(ctx, s.query(`INSERT INTO booking_v2.at_booking_orders
 (owner_id,trip_id,trip_entry,arrival,departure,units,inventory_name,variant_name,charging_unit,total_minor,voucher_id,discount_minor,status)
 VALUES($1,$2,true,$3,$4,$5,$6,$7,'entry',$8,$9,$10,$11) RETURNING id,status,expires_at`),
		booker, trip, item.Arrival, item.Departure, item.Units, item.InventoryName, item.VariantName, item.TotalMinor, item.VoucherID, item.DiscountMinor, state).Scan(&item.ID, &item.Status, &item.ExpiresAt)
	if err != nil {
		return Reservation{}, err
	}
	if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_trip_order_people(order_id,person_id,entry_variant_id,requirements_acknowledged)
 SELECT $1,id,$3,$4 FROM unnest($2::integer[]) AS selected(id)`), item.ID, pq.Array(people), request.VariantID, request.Acknowledged); err != nil {
		return Reservation{}, err
	}
	if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_inventory_quote_lines(reservation_id,charge_on,unit_price_minor)
 VALUES($1,$2,$3)`), item.ID, item.Arrival, admission.Price); err != nil {
		return Reservation{}, err
	}
	return item, tx.Commit()
}

func (s Store) holdTripEntry(ctx context.Context, tx *sqlx.Tx, item Reservation) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),$2)`, s.Schema, item.TripID); err != nil {
		return err
	}
	var limit sql.NullInt64
	err := tx.GetContext(ctx, &limit, s.query(`SELECT max_participants FROM booking_v2.at_trips
 WHERE id=$1 AND paid_entry AND start_date>=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date`), item.TripID)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_trip_attendance(trip_id,user_id,booker_id,requirements_acknowledged,order_id)
 SELECT $1,person_id,$2,requirements_acknowledged,$3 FROM booking_v2.at_trip_order_people
 WHERE order_id=$3 ORDER BY person_id ON CONFLICT DO NOTHING`), item.TripID, item.OwnerID, item.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != int64(item.Units) {
		return ErrParticipants
	}
	if limit.Valid {
		var count int64
		if err := tx.GetContext(ctx, &count, s.query(`SELECT count(*) FROM booking_v2.at_trip_attendance WHERE trip_id=$1`), item.TripID); err != nil {
			return err
		}
		if count > limit.Int64 {
			return ErrTripFull
		}
	}
	return nil
}

func (s Store) releaseTripEntry(ctx context.Context, tx *sqlx.Tx, id int) error {
	_, err := tx.ExecContext(ctx, s.query(`DELETE FROM booking_v2.at_trip_attendance WHERE order_id=$1`), id)
	return err
}
