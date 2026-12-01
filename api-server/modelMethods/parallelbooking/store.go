package parallelbooking

import (
	"context"
	"database/sql"
	"github.com/lib/pq"
	"strings"

	"github.com/jmoiron/sqlx"
)

type Trip struct {
	ID           int    `json:"id"`
	Title        string `json:"title"`
	Date         string `json:"date" db:"trip_date"`
	Leader       string `json:"leader"`
	Requirements string `json:"requirements"`
	Joined       bool   `json:"joined"`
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
	err := s.DB.SelectContext(ctx, &trips, s.query(`SELECT t.id,t.title,t.trip_date::text AS trip_date,
 u.name AS leader,t.requirements, EXISTS(SELECT 1 FROM booking_v2.attendance a
 WHERE a.trip_id=t.id AND a.user_id=$1) AS joined
 FROM booking_v2.trips t JOIN st_users u ON u.id=t.leader_id
 WHERE t.trip_date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date
 OR EXISTS(SELECT 1 FROM booking_v2.attendance a WHERE a.trip_id=t.id AND a.user_id=$1)
 ORDER BY t.trip_date,t.id LIMIT 100`), user)
	return trips, err
}

func (s Store) Create(ctx context.Context, title, date, requirements string, leader int) (int, error) {
	var id int
	err := s.DB.GetContext(ctx, &id, s.query(`INSERT INTO booking_v2.trips(title,trip_date,requirements,leader_id)
 SELECT $1,$2::date,$3,$4 WHERE $2::date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date RETURNING id`), title, date, requirements, leader)
	return id, err
}

func (s Store) Join(ctx context.Context, trip, user int) error {
	var id int
	return s.DB.GetContext(ctx, &id, s.query(`WITH eligible AS (
 SELECT id FROM booking_v2.trips WHERE id=$1 AND trip_date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date
 ), joined AS (
 INSERT INTO booking_v2.attendance(trip_id,user_id) SELECT id,$2 FROM eligible ON CONFLICT DO NOTHING
 ) SELECT id FROM eligible`), trip, user)
}

func (s Store) Cancel(ctx context.Context, trip, user int) error {
	_, err := s.DB.ExecContext(ctx, s.query(`DELETE FROM booking_v2.attendance a USING booking_v2.trips t
 WHERE a.trip_id=t.id AND a.trip_id=$1 AND a.user_id=$2
 AND t.trip_date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date`), trip, user)
	return err
}

func (s Store) Roster(ctx context.Context, trip, user int, anyTrip bool) ([]string, error) {
	var id int
	err := s.DB.GetContext(ctx, &id, s.query(`SELECT id FROM booking_v2.trips WHERE id=$1 AND ($3 OR leader_id=$2)`), trip, user, anyTrip)
	if err != nil {
		return nil, err
	}
	names := []string{}
	err = s.DB.SelectContext(ctx, &names, s.query(`SELECT u.name FROM booking_v2.attendance a JOIN st_users u ON u.id=a.user_id
 WHERE a.trip_id=$1 ORDER BY lower(u.name),u.id`), id)
	return names, err
}

var ErrUnavailable = sql.ErrNoRows
