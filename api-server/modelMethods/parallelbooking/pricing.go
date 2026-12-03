package parallelbooking

import "context"

type PriceRow struct {
	Seasonal    bool   `json:"seasonal,omitempty"`
	OfferingID  int    `json:"offering_id" db:"offering_id"`
	VariantID   int    `json:"variant_id" db:"variant_id"`
	Offering    string `json:"offering"`
	Variant     string `json:"variant"`
	Category    string `json:"category"`
	Unit        string `json:"unit"`
	EffectiveOn string `json:"effective_on" db:"effective_on"`
	AmountMinor *int64 `json:"amount_minor" db:"amount_minor"`
}

const nzToday = "(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date"

func (s Store) InventoryPricing(ctx context.Context, categoryID, offset int) ([]PriceRow, error) {
	rows := []PriceRow{}
	err := s.DB.SelectContext(ctx, &rows, s.query(`SELECT i.id AS offering_id,COALESCE(v.id,0) AS variant_id,
 i.name AS offering,COALESCE(v.name,'') AS variant,c.name AS category,COALESCE(v.charging_unit,'') AS unit,
 COALESCE(p.effective_on::text,'') AS effective_on,p.amount_minor,(v.season_id IS NOT NULL) AS seasonal
 FROM booking_v2.at_inventory i
 JOIN booking_v2.et_inventory_categories c ON c.id=COALESCE(i.category_id,CASE i.kind WHEN 'lodge' THEN 1 ELSE 2 END)
 LEFT JOIN booking_v2.at_inventory_variants v ON v.inventory_id=i.id AND NOT v.retired
 LEFT JOIN LATERAL (SELECT effective_on,amount_minor FROM booking_v2.at_inventory_variant_prices
 WHERE variant_id=v.id AND published AND effective_on<=`+nzToday+`
 AND (v.season_id IS NULL OR season_start_day IS NOT NULL)
 AND booking_v2.inventory_rate_covers(`+nzToday+`,season_start_day,season_length)
 ORDER BY effective_on DESC LIMIT 1) p ON true
 WHERE c.id=$1 ORDER BY lower(i.name),i.id,lower(v.name),v.id LIMIT 51 OFFSET $2`), categoryID, offset)
	return rows, err
}

func (s Store) MembershipPricing(ctx context.Context, offset int) ([]PriceRow, error) {
	rows := []PriceRow{}
	err := s.DB.SelectContext(ctx, &rows, s.query(`SELECT m.id AS offering_id,0 AS variant_id,m.name AS offering,
 m.kind AS variant,'Membership' AS category,CASE WHEN m.kind='life' THEN 'lifetime' ELSE 'year' END AS unit,
 COALESCE(p.effective_on::text,'') AS effective_on,p.amount_minor FROM booking_v2.at_membership_plans m
 LEFT JOIN LATERAL (SELECT effective_on,amount_minor FROM booking_v2.at_membership_prices
 WHERE plan_id=m.id AND effective_on<=`+nzToday+` ORDER BY effective_on DESC LIMIT 1) p ON true
 ORDER BY lower(m.name),m.id LIMIT 51 OFFSET $1`), offset)
	return rows, err
}

func (s Store) TripPricing(ctx context.Context, actor int, anyTrip bool, offset int) ([]PriceRow, error) {
	rows := []PriceRow{}
	err := s.DB.SelectContext(ctx, &rows, s.query(`SELECT t.id AS offering_id,COALESCE(v.id,0) AS variant_id,
 t.title AS offering,COALESCE(v.name,'') AS variant,'Trip' AS category,
 CASE WHEN t.paid_entry THEN 'person' ELSE '' END AS unit,COALESCE(p.effective_on::text,'') AS effective_on,
 CASE WHEN t.paid_entry THEN COALESCE(p.amount_minor,v.amount_minor) ELSE 0 END AS amount_minor
 FROM booking_v2.at_trips t LEFT JOIN booking_v2.at_trip_entry_variants v ON v.trip_id=t.id
 LEFT JOIN LATERAL (SELECT effective_on,amount_minor FROM booking_v2.at_trip_entry_prices
 WHERE variant_id=v.id AND effective_on<=`+nzToday+` ORDER BY effective_on DESC LIMIT 1) p ON true
 WHERE ($2 OR t.leader_id=$1) ORDER BY t.start_date DESC,lower(t.title),t.id,lower(v.name),v.id LIMIT 51 OFFSET $3`), actor, anyTrip, offset)
	return rows, err
}

func (s Store) TripPrices(ctx context.Context, tripID, variantID, actor int, anyTrip bool) ([]InventoryPrice, error) {
	prices := []InventoryPrice{}
	err := s.DB.SelectContext(ctx, &prices, s.query(`SELECT COALESCE(p.effective_on::text,'') AS effective_on,
 COALESCE(p.amount_minor,v.amount_minor) AS amount_minor
 FROM booking_v2.at_trip_entry_variants v JOIN booking_v2.at_trips t ON t.id=v.trip_id
 CROSS JOIN LATERAL (SELECT effective_on,amount_minor FROM booking_v2.at_trip_entry_prices WHERE variant_id=v.id
 UNION ALL SELECT NULL::date,v.amount_minor) p
 WHERE t.id=$1 AND v.id=$2 AND ($4 OR t.leader_id=$3) ORDER BY p.effective_on DESC NULLS LAST LIMIT 100`), tripID, variantID, actor, anyTrip)
	if err == nil && len(prices) == 0 {
		err = ErrUnavailable
	}
	return prices, err
}

func (s Store) PublishTripPrice(ctx context.Context, tripID, variantID, actor int, anyTrip bool, price InventoryPrice) error {
	var saved bool
	err := s.DB.GetContext(ctx, &saved, s.query(`WITH target AS (
 SELECT v.id FROM booking_v2.at_trip_entry_variants v JOIN booking_v2.at_trips t ON t.id=v.trip_id
 WHERE t.id=$1 AND v.id=$2 AND ($4 OR t.leader_id=$3)
 ), inserted AS (
 INSERT INTO booking_v2.at_trip_entry_prices(variant_id,effective_on,amount_minor)
 SELECT id,$5::date,$6 FROM target ON CONFLICT DO NOTHING RETURNING variant_id
 ) SELECT EXISTS(SELECT 1 FROM inserted) FROM target`), tripID, variantID, actor, anyTrip, price.EffectiveOn, price.AmountMinor)
	if err != nil {
		return err
	}
	if !saved {
		return ErrPriceExists
	}
	return nil
}
