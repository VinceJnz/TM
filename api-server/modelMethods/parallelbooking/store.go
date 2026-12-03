package parallelbooking

import (
	"context"
	"database/sql"
	"errors"
	"github.com/lib/pq"
	"strings"

	"github.com/jmoiron/sqlx"
)

type Trip struct {
	HasInventory           bool   `json:"has_inventory" db:"has_inventory"`
	MinimumPrice           *int64 `json:"minimum_price_minor,omitempty" db:"minimum_price_minor"`
	MaximumPrice           *int64 `json:"maximum_price_minor,omitempty" db:"maximum_price_minor"`
	Published              bool   `json:"published"`
	LeaderApproval         bool   `json:"leader_approval" db:"leader_approval"`
	PaidEntry              bool   `json:"paid_entry" db:"paid_entry"`
	ID                     int    `json:"id"`
	Title                  string `json:"title"`
	Date                   string `json:"date" db:"start_date"`
	EndDate                string `json:"end_date" db:"end_date"`
	Leader                 string `json:"leader"`
	Requirements           string `json:"requirements"`
	Joined                 bool   `json:"joined"`
	Attending              bool   `json:"attending"`
	RequireAcknowledgement bool   `json:"require_acknowledgement" db:"require_acknowledgement"`
}

type Store struct {
	DB     *sqlx.DB
	Schema string
}

func (s Store) query(statement string) string {
	return strings.ReplaceAll(statement, "booking_v2.", pq.QuoteIdentifier(s.Schema)+".")
}

func (s Store) List(ctx context.Context, user int) ([]Trip, error) {
	trips := []Trip{}
	err := s.DB.SelectContext(ctx, &trips, s.query(`SELECT t.id,t.title,t.published,t.start_date::text AS start_date,t.end_date::text AS end_date,
 rates.minimum_price_minor,rates.maximum_price_minor,
 EXISTS(SELECT 1 FROM booking_v2.at_trip_inventory_variants link JOIN booking_v2.at_inventory_variants v ON v.id=link.variant_id
 JOIN booking_v2.at_inventory i ON i.id=v.inventory_id WHERE link.trip_id=t.id AND NOT v.retired AND NOT i.retired) AS has_inventory,
 u.name AS leader,t.requirements,t.paid_entry,t.leader_approval,t.require_acknowledgement, EXISTS(SELECT 1 FROM booking_v2.at_trip_attendance a
 WHERE a.trip_id=t.id AND a.booker_id=$1 AND (a.order_id IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_booking_orders paid WHERE paid.id=a.order_id AND paid.status='confirmed'))) AS joined, EXISTS(SELECT 1 FROM booking_v2.at_trip_attendance a WHERE a.trip_id=t.id AND a.user_id=$1 AND (a.order_id IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_booking_orders paid WHERE paid.id=a.order_id AND paid.status='confirmed'))) AS attending
 FROM booking_v2.at_trips t JOIN st_users u ON u.id=t.leader_id
 LEFT JOIN LATERAL (
 SELECT min(price) AS minimum_price_minor,max(price) AS maximum_price_minor
 FROM (SELECT `+currentTripEntryRate+` AS price FROM booking_v2.at_trip_entry_variants v WHERE v.trip_id=t.id AND t.paid_entry) entries
 ) rates ON true
 WHERE (t.published AND t.start_date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date)
 OR EXISTS(SELECT 1 FROM booking_v2.at_trip_attendance a WHERE a.trip_id=t.id AND (a.booker_id=$1 OR a.user_id=$1))
 ORDER BY t.start_date,t.id LIMIT 100`), user)
	return trips, err
}

func (s Store) Create(ctx context.Context, title, date, endDate, requirements string, leader int) (int, error) {
	return s.Publish(ctx, title, date, endDate, requirements, leader, nil, false)
}
func (s Store) Publish(ctx context.Context, title, date, endDate, requirements string, leader int, capacity *int, acknowledgement bool, paid ...bool) (int, error) {
	policy := TripEntryPolicy{PaidEntry: len(paid) > 0 && paid[0]}
	return s.PublishTrip(ctx, title, date, endDate, requirements, leader, capacity, acknowledgement, policy)
}

type TripEntryPolicy struct {
	PaidEntry      bool
	LeaderApproval bool
}

func (s Store) PublishTrip(ctx context.Context, title, date, endDate, requirements string, leader int, capacity *int, acknowledgement bool, policy TripEntryPolicy) (int, error) {
	return s.CreateTrip(ctx, leader, TripDetails{
		Title: title, Date: date, EndDate: endDate, Requirements: requirements,
		Capacity: capacity, RequireAcknowledgement: acknowledgement,
		PaidEntry: policy.PaidEntry, LeaderApproval: policy.LeaderApproval,
	}, true)
}

type Person struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

var ErrTripFull = errors.New("trip is full")
var ErrAcknowledgement = errors.New("confirm trip requirements")
var ErrParticipants = errors.New("one or more participants are unavailable or already booked")

func (s Store) SearchPeople(ctx context.Context, trip, viewer int, search string) ([]Person, error) {
	people := []Person{}
	err := s.DB.SelectContext(ctx, &people, s.query(`SELECT u.id,u.name FROM st_users u
 WHERE (u.id=$2 OR u.user_account_hidden IS NOT TRUE)
 AND strpos(lower(u.name),lower($3))>0
 AND EXISTS(SELECT 1 FROM booking_v2.at_trips WHERE id=$1 AND published
 AND start_date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date)
 ORDER BY lower(u.name),lower(u.username),u.id LIMIT 25`), trip, viewer, search)
	return people, err
}

func (s Store) Join(ctx context.Context, trip, booker int, people ...int) error {
	return s.Confirm(ctx, trip, booker, false, people...)
}
func (s Store) Confirm(ctx context.Context, trip, booker int, acknowledged bool, people ...int) error {
	if len(people) == 0 {
		people = []int{booker}
	}
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.lockTrip(ctx, tx, trip); err != nil {
		return err
	}
	var rules struct {
		Capacity        sql.NullInt64 `db:"max_participants"`
		Acknowledgement bool          `db:"require_acknowledgement"`
	}
	err = tx.GetContext(ctx, &rules, s.query(`SELECT max_participants,require_acknowledgement FROM booking_v2.at_trips
 WHERE id=$1 AND published AND NOT paid_entry AND start_date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date`), trip)
	if err != nil {
		return err
	}
	if rules.Acknowledgement && !acknowledged {
		return ErrAcknowledgement
	}
	_, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_trip_attendance(trip_id,user_id,booker_id,requirements_acknowledged)
 SELECT $1,u.id,$2,$4 FROM st_users u
 WHERE u.id=ANY($3::integer[]) AND (u.id=$2 OR u.user_account_hidden IS NOT TRUE)
 ORDER BY u.id ON CONFLICT DO NOTHING`), trip, booker, pq.Array(people), acknowledged)
	if err != nil {
		return err
	}
	var owned int
	err = tx.GetContext(ctx, &owned, s.query(`SELECT count(*) FROM booking_v2.at_trip_attendance
 WHERE trip_id=$1 AND booker_id=$2 AND user_id=ANY($3::integer[])`), trip, booker, pq.Array(people))
	if err != nil {
		return err
	}
	if owned != len(people) {
		return ErrParticipants
	}
	if rules.Capacity.Valid {
		var total int64
		if err := tx.GetContext(ctx, &total, s.query(`SELECT count(*) FROM booking_v2.at_trip_attendance WHERE trip_id=$1`), trip); err != nil {
			return err
		}
		if total > rules.Capacity.Int64 {
			return ErrTripFull
		}
	}
	return tx.Commit()
}

func (s Store) Cancel(ctx context.Context, trip, user int) error {
	_, err := s.DB.ExecContext(ctx, s.query(`DELETE FROM booking_v2.at_trip_attendance a USING booking_v2.at_trips t
 WHERE a.trip_id=t.id AND a.trip_id=$1 AND a.booker_id=$2 AND a.order_id IS NULL
 AND t.start_date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date`), trip, user)
	return err
}

func (s Store) Roster(ctx context.Context, trip, user int, anyTrip bool) ([]string, error) {
	var id int
	err := s.DB.GetContext(ctx, &id, s.query(`SELECT id FROM booking_v2.at_trips WHERE id=$1 AND ($3 OR leader_id=$2)`), trip, user, anyTrip)
	if err != nil {
		return nil, err
	}
	names := []string{}
	err = s.DB.SelectContext(ctx, &names, s.query(`SELECT u.name FROM booking_v2.at_trip_attendance a JOIN st_users u ON u.id=a.user_id
 WHERE a.trip_id=$1 AND (a.order_id IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_booking_orders paid WHERE paid.id=a.order_id AND paid.status='confirmed')) ORDER BY lower(u.name),u.id`), id)
	return names, err
}

var ErrUnavailable = sql.ErrNoRows
