package tm2events

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"api-server/v2/modelMethods/resourcequery"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type Draft struct {
	Name                    string    `json:"name" db:"name"`
	Description             string    `json:"description" db:"description"`
	LeaderID                int       `json:"leader_user_id" db:"leader_user_id"`
	CommitteeID             int       `json:"committee_group_id" db:"committee_group_id"`
	StartsAt                time.Time `json:"starts_at" db:"starts_at"`
	EndsAt                  time.Time `json:"ends_at" db:"ends_at"`
	TimeZone                string    `json:"time_zone" db:"time_zone"`
	BookingOpensAt          time.Time `json:"booking_opens_at" db:"booking_opens_at"`
	BookingClosesAt         time.Time `json:"booking_closes_at" db:"booking_closes_at"`
	CancellationCutoffAt    time.Time `json:"cancellation_cutoff_at" db:"cancellation_cutoff_at"`
	CancellationPenaltyBPS  int       `json:"cancellation_penalty_bps" db:"cancellation_penalty_bps"`
	ResponseRetentionMonths int       `json:"response_retention_months" db:"response_retention_months"`
}

type Event struct {
	ID int64 `json:"id" db:"id"`
	Draft
	State                   string `json:"state" db:"state"`
	Version                 int64  `json:"version" db:"version"`
	QuestionnaireRevisionID *int64 `json:"questionnaire_revision_id" db:"questionnaire_revision_id"`
}

type Store struct{ DB *sqlx.DB }

type Choices struct {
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
		err = s.DB.GetContext(ctx, &choices, "SELECT * FROM "+ns+".event_admin_choices()")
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
	return resourcequery.SelectPage[Event](ctx, s.DB, page, `SELECT id, name, description,
		leader_user_id, committee_group_id, starts_at, ends_at, time_zone,
		booking_opens_at, booking_closes_at, cancellation_cutoff_at, cancellation_penalty_bps,
		response_retention_months, state, version, questionnaire_revision_id FROM `+ns+`.at_tm2_events`)
}

func (s Store) Publish(ctx context.Context, id int, revision, version int64) (string, error) {
	var result string
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &result, "SELECT "+ns+".publish_event($1,$2,$3)", id, revision, version)
	}
	return result, err
}

func (s Store) CreateDraft(ctx context.Context, draft Draft) (sql.NullInt64, error) {
	var id sql.NullInt64
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &id, "SELECT "+ns+".create_event_draft($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)",
			draft.Name, draft.Description, draft.LeaderID, draft.CommitteeID, draft.StartsAt, draft.EndsAt, draft.TimeZone,
			draft.BookingOpensAt, draft.BookingClosesAt, draft.CancellationCutoffAt,
			draft.CancellationPenaltyBPS, draft.ResponseRetentionMonths)
	}
	return id, err
}

func (s Store) ReserveProduct(ctx context.Context, eventID int, productID int64, variants []int64, required bool) (int, error) {
	var days int
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &days, "SELECT "+ns+".reserve_event_product($1,$2,$3::bigint[],$4)",
			eventID, productID, pq.Array(variants), required)
	}
	return days, err
}
