package tm2bookings

import (
	"context"
	"encoding/json"
	"time"

	"api-server/v2/modelMethods/resourcequery"
	"api-server/v2/models"
)

type Event struct {
	Location    string    `json:"location" db:"location"`
	Type        string    `json:"trip_type" db:"trip_type"`
	ID          int64     `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	StartsAt    time.Time `json:"starts_at" db:"starts_at"`
	EndsAt      time.Time `json:"ends_at" db:"ends_at"`
	TimeZone    string    `json:"time_zone" db:"time_zone"`
}

type EventForm struct {
	ID                      int64           `json:"id" db:"id"`
	Name                    string          `json:"name" db:"name"`
	StartsOn                string          `json:"starts_on" db:"starts_on"`
	EndsOn                  string          `json:"ends_on" db:"ends_on"`
	QuestionnaireRevisionID int64           `json:"questionnaire_revision_id" db:"questionnaire_revision_id"`
	Questions               json.RawMessage `json:"questions" db:"questions"`
}

type EventOffer struct {
	ID          int64  `json:"id" db:"id"`
	ProductID   int64  `json:"product_id" db:"product_id"`
	ProductName string `json:"product_name" db:"product_name"`
	VariantName string `json:"variant_name" db:"variant_name"`
	ChargeUnit  string `json:"charge_unit" db:"charge_unit"`
	PriceMinor  int64  `json:"price_minor" db:"price_minor"`
	Currency    string `json:"currency" db:"currency"`
	Required    bool   `json:"required_per_participant" db:"required_per_participant"`
}

type EventPerson struct {
	AccountID   *int32  `json:"account_id"`
	DisplayName string  `json:"display_name"`
	BirthDate   *string `json:"birth_date"`
}

type EventChoice struct {
	VariantID  int64  `json:"variant_id"`
	PriceMinor *int64 `json:"price_minor"`
}

type EventParticipant struct {
	EventPerson
	StartDate string                     `json:"start_date"`
	EndDate   string                     `json:"end_date"`
	Choices   []EventChoice              `json:"choices"`
	Answers   map[string]json.RawMessage `json:"answers"`
}

type EventDraft struct {
	QuestionnaireRevisionID int64              `json:"questionnaire_revision_id"`
	People                  []EventParticipant `json:"people"`
}

type MemberChoice struct {
	ID   int    `json:"id" db:"id"`
	Name string `json:"name" db:"name"`
}

func (s Store) Events(ctx context.Context, page resourcequery.Page) ([]Event, resourcequery.PageInfo, error) {
	ns, err := s.namespace(ctx)
	if err != nil {
		return nil, resourcequery.PageInfo{}, err
	}
	return resourcequery.SelectPage[Event](ctx, s.DB, page,
		`SELECT b.id,b.name,b.description,b.starts_at,b.ends_at,b.time_zone,e.location,coalesce(t.type,'') AS trip_type
 FROM `+ns+`.bookable_events() b JOIN at_tm2_events e ON b.id=e.id LEFT JOIN et_trip_type t ON t.id=e.trip_type_id`)
}

func (s Store) EventForm(ctx context.Context, eventID int) (EventForm, error) {
	var form EventForm
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &form, `SELECT id,name,to_char(starts_on,'YYYY-MM-DD') AS starts_on,
			to_char(ends_on,'YYYY-MM-DD') AS ends_on,questionnaire_revision_id,questions
			FROM `+ns+`.event_booking_form($1)`, eventID)
	}
	return form, err
}

func (f EventForm) Questionnaire() (models.Questionnaire, error) {
	var result models.Questionnaire
	err := json.Unmarshal(f.Questions, &result.Questions)
	return result, err
}

func (s Store) EventOffers(ctx context.Context, eventID, owner int, person EventPerson) ([]EventOffer, error) {
	items := []EventOffer{}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.SelectContext(ctx, &items, `SELECT id,product_id,product_name,variant_name,charge_unit,
			price_minor,currency,required_per_participant FROM `+ns+`.event_participant_offers($1,$2,$3,$4::date)
			ORDER BY lower(product_name),lower(variant_name),id`, eventID, owner, person.AccountID, person.BirthDate)
	}
	return items, err
}

func (s Store) SearchParticipants(ctx context.Context, owner int, search string) ([]MemberChoice, error) {
	items := []MemberChoice{}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.SelectContext(ctx, &items, "SELECT id,name FROM "+ns+".search_event_participants($1,$2)", owner, search)
	}
	return items, err
}

func (s Store) CreateEventDraft(ctx context.Context, eventID, owner int, input EventDraft) (Quote, error) {
	var quote Quote
	people, err := json.Marshal(input.People)
	if err != nil {
		return quote, err
	}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &quote, "SELECT booking_id,amount_minor,currency FROM "+
			ns+".create_event_booking_draft($1,$2,$3,$4::jsonb)", eventID, owner, input.QuestionnaireRevisionID, string(people))
	}
	return quote, err
}
