package api

import (
	"encoding/json"
	"time"
)

type TM2Booking struct {
	ID          int64  `json:"id"`
	EventID     *int64 `json:"event_id"`
	Title       string `json:"title"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	State       string `json:"state"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

type TM2DirectOffer struct {
	ID          int64  `json:"id"`
	ProductID   int64  `json:"product_id"`
	ProductName string `json:"product_name"`
	VariantName string `json:"variant_name"`
	Description string `json:"description"`
	ChargeUnit  string `json:"charge_unit"`
	PriceMinor  int64  `json:"price_minor"`
	Currency    string `json:"currency"`
}

type TM2DirectDraft struct {
	VariantID  int64  `json:"variant_id"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
	Quantity   int32  `json:"quantity"`
	PriceMinor int64  `json:"price_minor"`
	Currency   string `json:"currency"`
}

type TM2BookableEvent struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	TimeZone    string    `json:"time_zone"`
}

type TM2EventBookingForm struct {
	ID                      int64      `json:"id"`
	Name                    string     `json:"name"`
	StartsOn                string     `json:"starts_on"`
	EndsOn                  string     `json:"ends_on"`
	QuestionnaireRevisionID int64      `json:"questionnaire_revision_id"`
	Questions               []Question `json:"questions"`
}

type TM2EventOffer struct {
	TM2DirectOffer
	Required bool `json:"required_per_participant"`
}

type TM2EventPerson struct {
	AccountID   *int   `json:"account_id,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	BirthDate   string `json:"birth_date,omitempty"`
}

type TM2EventChoice struct {
	VariantID  int64 `json:"variant_id"`
	PriceMinor int64 `json:"price_minor"`
}

type TM2EventParticipant struct {
	TM2EventPerson
	StartDate string                     `json:"start_date"`
	EndDate   string                     `json:"end_date"`
	Choices   []TM2EventChoice           `json:"choices"`
	Answers   map[string]json.RawMessage `json:"answers"`
}

type TM2EventBookingDraft struct {
	QuestionnaireRevisionID int64                 `json:"questionnaire_revision_id"`
	People                  []TM2EventParticipant `json:"people"`
}
