package tm2cycles

import (
	"context"

	"api-server/v2/modelMethods/resourcequery"
	"github.com/lib/pq"
)

type Offer struct {
	CycleID        int64  `json:"cycle_id" db:"cycle_id"`
	VariantID      int64  `json:"variant_id" db:"variant_id"`
	ProductName    string `json:"product_name" db:"product_name"`
	VariantName    string `json:"variant_name" db:"variant_name"`
	StartsOn       string `json:"starts_on" db:"starts_on"`
	EndsOn         string `json:"ends_on" db:"ends_on"`
	FullPriceMinor int64  `json:"full_price_minor" db:"full_price_minor"`
	AmountMinor    int64  `json:"amount_minor" db:"amount_minor"`
	Currency       string `json:"currency" db:"currency"`
}

func (s Store) Offers(ctx context.Context, userID int, limit, offset int) ([]Offer, resourcequery.PageInfo, error) {
	info := resourcequery.PageInfo{Limit: limit, NextOffset: -1}
	var namespace string
	if err := s.DB.GetContext(ctx, &namespace, NamespaceQuery); err != nil {
		return nil, info, err
	}
	items := []Offer{}
	err := s.DB.SelectContext(ctx, &items, `
		SELECT cycle_id, variant_id, product_name, variant_name,
		       to_char(starts_on, 'YYYY-MM-DD') AS starts_on, to_char(ends_on, 'YYYY-MM-DD') AS ends_on,
		       full_price_minor, amount_minor, currency
		FROM `+pq.QuoteIdentifier(namespace)+`.membership_offers($1, (statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date)
		ORDER BY starts_on, cycle_id, variant_id LIMIT $2 OFFSET $3`, userID, limit+1, offset)
	if err != nil {
		return nil, info, err
	}
	if len(items) > limit {
		items = items[:limit]
		info.NextOffset = offset + limit
	}
	return items, info, nil
}
