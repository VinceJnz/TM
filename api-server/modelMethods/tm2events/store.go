package tm2events

import (
	"context"
	"encoding/json"
	"time"

	"api-server/v2/modelMethods/resourcequery"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type Draft struct {
	Location                string     `json:"location" db:"location"`
	TripType                *int       `json:"trip_type_id" db:"trip_type_id"`
	Name                    string     `json:"name" db:"name"`
	Description             string     `json:"description" db:"description"`
	LeaderID                *int       `json:"leader_user_id" db:"leader_user_id"`
	PlanningID              *int       `json:"planning_group_id" db:"planning_group_id"`
	Capacity                *int       `json:"capacity" db:"capacity"`
	CommitteeID             int        `json:"committee_group_id" db:"committee_group_id"`
	StartsAt                time.Time  `json:"starts_at" db:"starts_at"`
	EndsAt                  time.Time  `json:"ends_at" db:"ends_at"`
	TimeZone                string     `json:"time_zone" db:"time_zone"`
	BookingOpensAt          *time.Time `json:"booking_opens_at" db:"booking_opens_at"`
	BookingClosesAt         time.Time  `json:"booking_closes_at" db:"booking_closes_at"`
	CancellationCutoffAt    time.Time  `json:"cancellation_cutoff_at" db:"cancellation_cutoff_at"`
	CancellationPenaltyBPS  *int       `json:"cancellation_penalty_bps" db:"cancellation_penalty_bps"`
	ResponseRetentionMonths int        `json:"response_retention_months" db:"response_retention_months"`
}

type Event struct {
	Advertised  bool  `json:"advertised" db:"advertised"`
	HasBookings bool  `json:"has_bookings" db:"has_bookings"`
	ID          int64 `json:"id" db:"id"`
	Draft
	State                   string `json:"state" db:"state"`
	Version                 int64  `json:"version" db:"version"`
	QuestionnaireRevisionID *int64 `json:"questionnaire_revision_id" db:"questionnaire_revision_id"`
}

type Store struct{ DB *sqlx.DB }

type BookingPolicy struct {
	OpenDays   *int  `json:"open_days"`
	CloseDays  int   `json:"close_days"`
	CutoffDays int   `json:"cutoff_days"`
	PenaltyBPS *int  `json:"cancellation_penalty_bps"`
	Version    int64 `json:"version"`
}

func (s Store) UpdateBookingPolicy(ctx context.Context, actor int, p BookingPolicy) error {
	var version int64
	return s.DB.GetContext(ctx, &version, `UPDATE at_tm2_booking_policy
        SET open_days=$1,close_days=$2,cutoff_days=$3,version=version+1,modified_by=$4,modified_at=statement_timestamp(),
            cancellation_penalty_bps=coalesce($6,cancellation_penalty_bps)
        WHERE singleton AND version=$5 RETURNING version`, p.OpenDays, p.CloseDays, p.CutoffDays, actor, p.Version, p.PenaltyBPS)
}

type Choices struct {
	Policy         json.RawMessage `json:"booking_policy" db:"booking_policy"`
	Types          json.RawMessage `json:"trip_types" db:"trip_types"`
	Leaders        json.RawMessage `json:"leaders" db:"leaders"`
	Committees     json.RawMessage `json:"committees" db:"committees"`
	Questionnaires json.RawMessage `json:"questionnaires" db:"questionnaires"`
	Products       json.RawMessage `json:"products" db:"products"`
}

type ProductSummary struct {
	ID       int64  `json:"id" db:"id"`
	Name     string `json:"name" db:"name"`
	Required bool   `json:"required_per_participant" db:"required_per_participant"`
	Dates    int64  `json:"reserved_dates" db:"reserved_dates"`
}

func (s Store) namespace(ctx context.Context) (string, error) {
	var namespace string
	err := s.DB.GetContext(ctx, &namespace, tm2cycles.NamespaceQuery)
	return pq.QuoteIdentifier(namespace), err
}

func (s Store) Choices(ctx context.Context) (Choices, error) {
	var choices Choices
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &choices, `SELECT leaders,committees,questionnaires,products,
 (SELECT jsonb_build_object('open_days',open_days,'close_days',close_days,'cutoff_days',cutoff_days,'version',version,
   'cancellation_penalty_bps',cancellation_penalty_bps)
  FROM at_tm2_booking_policy WHERE singleton) AS booking_policy,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',type) ORDER BY lower(type),id) FROM et_trip_type),'[]') AS trip_types
 FROM `+ns+".event_admin_choices()")
	}
	return choices, err
}

func (s Store) Products(ctx context.Context, eventID int) ([]ProductSummary, error) {
	items := []ProductSummary{}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.SelectContext(ctx, &items, "SELECT * FROM "+ns+".event_product_summaries($1)", eventID)
	}
	return items, err
}

func (s Store) List(ctx context.Context, page resourcequery.Page) ([]Event, resourcequery.PageInfo, error) {
	ns, err := s.namespace(ctx)
	if err != nil {
		return nil, resourcequery.PageInfo{}, err
	}
	return resourcequery.SelectPage[Event](ctx, s.DB, page, `SELECT id, name, description, location, trip_type_id,
		leader_user_id, planning_group_id, capacity, committee_group_id, starts_at, ends_at, time_zone,
        `+ns+`.event_has_bookings(id) AS has_bookings,
		booking_opens_at, booking_closes_at, cancellation_cutoff_at, cancellation_penalty_bps,
		response_retention_months, (advertised AND state='draft') AS advertised, state, version, questionnaire_revision_id FROM `+ns+`.at_tm2_events`)
}

func (s Store) Publish(ctx context.Context, id int, revision, version int64) (string, error) {
	var result string
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &result, "SELECT "+ns+".publish_event($1,$2,$3)", id, revision, version)
	}
	return result, err
}

func (s Store) ReserveProduct(ctx context.Context, eventID int, productID int64, variants []int64, required bool, version *int64) (int, error) {
	var days int
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &days, "SELECT "+ns+".reserve_planned_product($1,$2,$3::bigint[],$4,$5)",
			eventID, productID, pq.Array(variants), required, version)
	}
	return days, err
}
