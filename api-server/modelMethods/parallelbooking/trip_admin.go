package parallelbooking

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
)

type TripDetails struct {
	Title                  string `json:"title"`
	Date                   string `json:"date" db:"start_date"`
	EndDate                string `json:"end_date" db:"end_date"`
	Requirements           string `json:"requirements"`
	Capacity               *int   `json:"max_participants" db:"max_participants"`
	RequireAcknowledgement bool   `json:"require_acknowledgement" db:"require_acknowledgement"`
	PaidEntry              bool   `json:"paid_entry" db:"paid_entry"`
	LeaderApproval         bool   `json:"leader_approval" db:"leader_approval"`
	InitialPrice           *int64 `json:"initial_price_minor,omitempty" db:"-"`
}

type OrganiserTrip struct {
	TripDetails
	ID          int    `json:"id"`
	Leader      string `json:"leader"`
	LeaderID    int    `json:"leader_id" db:"leader_id"`
	Published   bool   `json:"published"`
	Version     int    `json:"version"`
	HasVariants bool   `json:"has_entry_variants" db:"has_entry_variants"`
	Joined      bool   `json:"joined"`
	Attending   bool   `json:"attending"`
}

var (
	ErrStaleTrip     = errors.New("trip version is stale")
	ErrTripDates     = errors.New("active bookings or lodge allocations prevent moving the trip")
	ErrTripRules     = errors.New("active bookings protect the trip requirements and booking rules")
	ErrTripEntryRate = errors.New("add an entry option with a price before publishing")
	ErrTripPast      = errors.New("the start date has passed")
)

const organiserTripColumns = `t.id,t.title,t.start_date::text AS start_date,t.end_date::text AS end_date,t.requirements,
 t.max_participants,t.require_acknowledgement,t.paid_entry,t.leader_approval,t.leader_id,u.name AS leader,
 t.published,t.version,EXISTS(SELECT 1 FROM booking_v2.at_trip_entry_variants WHERE trip_id=t.id) AS has_entry_variants`

func (s Store) OrganiserTrips(ctx context.Context, actor int, anyTrip bool) ([]OrganiserTrip, error) {
	items := []OrganiserTrip{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT `+organiserTripColumns+`,
 COALESCE(attendance.joined,false) AS joined, COALESCE(attendance.attending,false) AS attending
 FROM booking_v2.at_trips t JOIN st_users u ON u.id=t.leader_id
 LEFT JOIN LATERAL (
  SELECT bool_or(a.booker_id=$1) AS joined,bool_or(a.user_id=$1) AS attending
  FROM booking_v2.at_trip_attendance a
  LEFT JOIN booking_v2.at_booking_orders o ON o.id=a.order_id
  WHERE a.trip_id=t.id AND (a.user_id=$1 OR a.booker_id=$1) AND (a.order_id IS NULL OR o.status='confirmed')
 ) attendance ON true
 WHERE ($2 OR t.leader_id=$1)
 ORDER BY (t.start_date>=`+nzToday+`) DESC,t.start_date DESC,t.id DESC LIMIT 100`), actor, anyTrip)
	return items, err
}

func (s Store) OrganiserTripVariants(ctx context.Context, trip, actor int, anyTrip bool) ([]TripEntryVariant, error) {
	var id int
	err := s.DB.GetContext(ctx, &id, s.query(`SELECT id FROM booking_v2.at_trips WHERE id=$1 AND ($3 OR leader_id=$2)`), trip, actor, anyTrip)
	if err != nil {
		return nil, err
	}
	return s.TripEntryVariants(ctx, id)
}

func (s Store) lockTrip(ctx context.Context, tx *sqlx.Tx, id int) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),$2)`, s.Schema, id)
	return err
}

func (s Store) writeInitialTripEntry(ctx context.Context, tx *sqlx.Tx, id int, details TripDetails) error {
	if details.InitialPrice != nil {
		_, err := tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_trip_entry_variants(trip_id,name,amount_minor)
 VALUES($1,'Standard entry',$2)`), id, *details.InitialPrice)
		return err
	}
	if details.LeaderApproval && !details.PaidEntry {
		_, err := tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_trip_entry_variants(trip_id,name,amount_minor)
 VALUES($1,'Free attendance',0)`), id)
		return err
	}
	return nil
}

func (s Store) CreateTrip(ctx context.Context, actor int, details TripDetails, published bool) (int, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var id int
	err = tx.GetContext(ctx, &id, s.query(`INSERT INTO booking_v2.at_trips(title,start_date,end_date,requirements,leader_id,max_participants,require_acknowledgement,paid_entry,leader_approval,published)
 SELECT $1,$2::date,$3::date,$4,$5,$6,$7,$8,$9,$10 WHERE NOT $10 OR $2::date>=`+nzToday+` RETURNING id`),
		details.Title, details.Date, details.EndDate, details.Requirements, actor, details.Capacity,
		details.RequireAcknowledgement, details.PaidEntry || details.LeaderApproval, details.LeaderApproval, published)
	if errors.Is(err, ErrUnavailable) {
		return 0, ErrTripPast
	}
	if err != nil {
		return 0, err
	}
	if err := s.writeInitialTripEntry(ctx, tx, id, details); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s Store) lockOrganiserTrip(ctx context.Context, tx *sqlx.Tx, id, actor, version int, anyTrip bool) (OrganiserTrip, error) {
	var trip OrganiserTrip
	if err := s.lockTrip(ctx, tx, id); err != nil {
		return trip, err
	}
	err := tx.GetContext(ctx, &trip, s.query(`SELECT `+organiserTripColumns+`
 FROM booking_v2.at_trips t JOIN st_users u ON u.id=t.leader_id
 WHERE t.id=$1 AND ($3 OR t.leader_id=$2)`), id, actor, anyTrip)
	if err == nil && trip.Version != version {
		err = ErrStaleTrip
	}
	return trip, err
}

func (s Store) EditTrip(ctx context.Context, id, actor, version int, anyTrip bool, details TripDetails) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := s.lockOrganiserTrip(ctx, tx, id, actor, version, anyTrip)
	if err != nil {
		return err
	}
	var usage struct {
		Places int
		Orders bool
		Lodge  bool
		Past   bool
	}
	err = tx.GetContext(ctx, &usage, s.query(`SELECT
 (SELECT count(*) FROM booking_v2.at_trip_attendance WHERE trip_id=$1) AS places,
 EXISTS(SELECT 1 FROM booking_v2.at_booking_orders WHERE trip_id=$1 AND
   (status IN ('awaiting_approval','pending_payment','confirmed') OR (status='draft' AND expires_at>CURRENT_TIMESTAMP))) AS orders,
 EXISTS(SELECT 1 FROM booking_v2.at_lodge_allocations WHERE trip_id=$1 AND released_at IS NULL) AS lodge,
 ($2::date < `+nzToday+`) AS past`), id, details.Date)
	if err != nil {
		return err
	}
	changedDates := details.Date != current.Date || details.EndDate != current.EndDate
	hasBookings := usage.Places > 0 || usage.Orders
	paid := details.PaidEntry || details.LeaderApproval
	if changedDates && (hasBookings || usage.Lodge) {
		return ErrTripDates
	}
	if changedDates && current.Published && usage.Past {
		return ErrTripPast
	}
	if hasBookings && (paid != current.PaidEntry || details.LeaderApproval != current.LeaderApproval ||
		details.RequireAcknowledgement != current.RequireAcknowledgement ||
		(current.RequireAcknowledgement && details.Requirements != current.Requirements)) {
		return ErrTripRules
	}
	if details.Capacity != nil && *details.Capacity < usage.Places {
		return ErrTripFull
	}
	if current.HasVariants && details.InitialPrice != nil {
		return ErrStaleTrip
	}
	if paid && !current.HasVariants {
		if current.Published && details.PaidEntry && details.InitialPrice == nil {
			return ErrTripEntryRate
		}
		if err := s.writeInitialTripEntry(ctx, tx, id, details); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_trips SET title=$2,start_date=$3,end_date=$4,requirements=$5,
 max_participants=$6,require_acknowledgement=$7,paid_entry=$8,leader_approval=$9,version=version+1 WHERE id=$1`),
		id, details.Title, details.Date, details.EndDate, details.Requirements, details.Capacity,
		details.RequireAcknowledgement, paid, details.LeaderApproval)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s Store) SetTripPublication(ctx context.Context, id, actor, version int, anyTrip, published bool) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := s.lockOrganiserTrip(ctx, tx, id, actor, version, anyTrip)
	if err != nil {
		return err
	}
	if current.Published == published {
		return tx.Commit()
	}
	if published {
		if current.PaidEntry && !current.HasVariants {
			return ErrTripEntryRate
		}
		var past bool
		if err := tx.GetContext(ctx, &past, `SELECT $1::date < `+nzToday, current.Date); err != nil {
			return err
		}
		if past {
			return ErrTripPast
		}
	}
	_, err = tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_trips SET published=$2,version=version+1 WHERE id=$1`), id, published)
	if err != nil {
		return err
	}
	return tx.Commit()
}
