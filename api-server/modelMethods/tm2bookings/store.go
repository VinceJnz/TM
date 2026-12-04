package tm2bookings

import (
	"context"

	"api-server/v2/modelMethods/resourcequery"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type Store struct{ DB *sqlx.DB }

type Offer struct {
	ID          int64  `json:"id" db:"id"`
	ProductID   int64  `json:"product_id" db:"product_id"`
	ProductName string `json:"product_name" db:"product_name"`
	VariantName string `json:"variant_name" db:"variant_name"`
	Description string `json:"description" db:"description"`
	ChargeUnit  string `json:"charge_unit" db:"charge_unit"`
	PriceMinor  int64  `json:"price_minor" db:"price_minor"`
	Currency    string `json:"currency" db:"currency"`
}

type Booking struct {
	ID          int64  `json:"id" db:"id"`
	EventID     *int64 `json:"event_id" db:"event_id"`
	Title       string `json:"title" db:"title"`
	StartDate   string `json:"start_date" db:"start_date"`
	EndDate     string `json:"end_date" db:"end_date"`
	State       string `json:"state" db:"state"`
	AmountMinor int64  `json:"amount_minor" db:"amount_minor"`
	Currency    string `json:"currency" db:"currency"`
}

type DirectDraft struct {
	VariantID  int64  `json:"variant_id"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
	Quantity   int32  `json:"quantity"`
	PriceMinor *int64 `json:"price_minor"`
	Currency   string `json:"currency"`
}

type Quote struct {
	BookingID   int64  `json:"booking_id" db:"booking_id"`
	AmountMinor int64  `json:"amount_minor" db:"amount_minor"`
	Currency    string `json:"currency" db:"currency"`
}

func (s Store) namespace(ctx context.Context) (string, error) {
	var namespace string
	err := s.DB.GetContext(ctx, &namespace, tm2cycles.NamespaceQuery)
	return pq.QuoteIdentifier(namespace), err
}

func (s Store) DirectOffers(ctx context.Context, owner int, date string, page resourcequery.Page) ([]Offer, resourcequery.PageInfo, error) {
	ns, err := s.namespace(ctx)
	if err != nil {
		return nil, resourcequery.PageInfo{}, err
	}
	return resourcequery.SelectPage[Offer](ctx, s.DB, page,
		`SELECT id, product_id, product_name, variant_name, description, charge_unit, price_minor, currency
		FROM `+ns+`.direct_booking_offers($1, COALESCE(NULLIF($2,'')::date,
		    (statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date))`, owner, date)
}

func (s Store) List(ctx context.Context, owner int, page resourcequery.Page) ([]Booking, resourcequery.PageInfo, error) {
	info := resourcequery.PageInfo{Limit: page.Limit, NextOffset: -1, Cursor: page.Cursor}
	items := []Booking{}
	ns, err := s.namespace(ctx)
	if err != nil {
		return nil, info, err
	}
	offset := page.Offset
	if page.Cursor {
		offset = 0
	}
	err = s.DB.SelectContext(ctx, &items, `SELECT id, event_id, title, to_char(start_date,'YYYY-MM-DD') AS start_date,
		to_char(end_date,'YYYY-MM-DD') AS end_date, state, amount_minor, currency
		FROM `+ns+`.list_my_bookings($1,$2,$3,$4)`, owner, page.After, offset, page.Limit+1)
	if err != nil {
		return nil, info, err
	}
	if len(items) > page.Limit {
		items = items[:page.Limit]
		info.NextOffset = page.Offset + page.Limit
		info.NextCursor = items[len(items)-1].ID
	}
	return items, info, nil
}

func (s Store) CreateDirectDraft(ctx context.Context, owner int, input DirectDraft) (Quote, error) {
	var quote Quote
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &quote, "SELECT * FROM "+ns+".create_direct_booking_draft($1,$2,$3::date,$4::date,$5,$6,$7)",
			owner, input.VariantID, input.StartDate, input.EndDate, input.Quantity, input.PriceMinor, input.Currency)
	}
	return quote, err
}
