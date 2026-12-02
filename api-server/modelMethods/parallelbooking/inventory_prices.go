package parallelbooking

import (
	"context"
	"errors"
)

type InventoryVariant struct {
	MemberStatusID *int   `json:"member_status_id,omitempty" db:"member_status_id"`
	AgeGroupID     *int   `json:"age_group_id,omitempty" db:"age_group_id"`
	SeasonID       *int   `json:"season_id,omitempty" db:"season_id"`
	ID             int    `json:"id"`
	Name           string `json:"name"`
	ChargingUnit   string `json:"charging_unit" db:"charging_unit"`
	MemberOnly     bool   `json:"member_only" db:"member_only"`
	AmountMinor    *int64 `json:"amount_minor,omitempty" db:"amount_minor"`
}

func (s Store) InventoryVariantsAt(ctx context.Context, inventoryID int, start string) ([]InventoryVariant, error) {
	items := []InventoryVariant{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT v.id,v.name,v.charging_unit,v.member_only,v.member_status_id,v.age_group_id,v.season_id,
 (SELECT p.amount_minor FROM booking_v2.at_inventory_variant_prices p WHERE p.variant_id=v.id AND p.effective_on<=$2::date
  ORDER BY p.effective_on DESC LIMIT 1) AS amount_minor
 FROM booking_v2.at_inventory_variants v WHERE v.inventory_id=$1 ORDER BY lower(v.name),v.id LIMIT 100`), inventoryID, start)
	return items, err
}

type InventoryPrice struct {
	EffectiveOn string `json:"effective_on" db:"effective_on"`
	AmountMinor int64  `json:"amount_minor" db:"amount_minor"`
}

var ErrVariantUnavailable = errors.New("inventory variant unavailable for the selected stock")
var ErrPriceExists = errors.New("a price already starts on that date")

func (s Store) InventoryVariants(ctx context.Context, inventoryID int) ([]InventoryVariant, error) {
	items := []InventoryVariant{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT id,name,charging_unit,member_only,member_status_id,age_group_id,season_id FROM booking_v2.at_inventory_variants
 WHERE inventory_id=$1 ORDER BY lower(name),id LIMIT 100`), inventoryID)
	return items, err
}

func (s Store) RegisterInventoryVariant(ctx context.Context, inventoryID int, in InventoryVariant) (InventoryVariant, error) {
	err := s.DB.GetContext(ctx, &in, s.query(`INSERT INTO booking_v2.at_inventory_variants(inventory_id,name,charging_unit,member_only,member_status_id,age_group_id,season_id)
 SELECT id,$2,$3,$4,$5,$6,$7 FROM booking_v2.at_inventory WHERE id=$1
 AND ((kind='lodge' AND $3='night') OR (kind='equipment' AND $3 IN ('day','week')))
 AND ($5::integer IS NULL OR EXISTS(SELECT 1 FROM et_member_status WHERE id=$5))
 AND ($6::integer IS NULL OR EXISTS(SELECT 1 FROM et_user_age_groups WHERE id=$6))
 AND ($7::integer IS NULL OR EXISTS(SELECT 1 FROM et_seasons WHERE id=$7 AND start_day BETWEEN 1 AND 365 AND length BETWEEN 1 AND 365))
 ON CONFLICT DO NOTHING RETURNING id,name,charging_unit,member_only,member_status_id,age_group_id,season_id`), inventoryID, in.Name, in.ChargingUnit, in.MemberOnly, in.MemberStatusID, in.AgeGroupID, in.SeasonID)
	if errors.Is(err, ErrUnavailable) {
		return InventoryVariant{}, ErrVariantUnavailable
	}
	return in, err
}

func (s Store) InventoryPrices(ctx context.Context, inventoryID, variantID int) ([]InventoryPrice, error) {
	items := []InventoryPrice{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT p.effective_on::text AS effective_on,p.amount_minor
 FROM booking_v2.at_inventory_variant_prices p JOIN booking_v2.at_inventory_variants v ON v.id=p.variant_id
 WHERE v.inventory_id=$1 AND v.id=$2 ORDER BY p.effective_on DESC LIMIT 100`), inventoryID, variantID)
	return items, err
}

func (s Store) PublishInventoryPrice(ctx context.Context, inventoryID, variantID int, price InventoryPrice) error {
	result, err := s.DB.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_inventory_variant_prices(variant_id,effective_on,amount_minor)
 SELECT id,$3::date,$4 FROM booking_v2.at_inventory_variants WHERE inventory_id=$1 AND id=$2
 ON CONFLICT DO NOTHING`), inventoryID, variantID, price.EffectiveOn, price.AmountMinor)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrPriceExists
	}
	return nil
}

type PricingOption struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type InventoryPricingOptions struct {
	Memberships []PricingOption `json:"memberships"`
	AgeGroups   []PricingOption `json:"age_groups"`
	Seasons     []PricingOption `json:"seasons"`
}

func (s Store) PricingOptions(ctx context.Context) (InventoryPricingOptions, error) {
	items := InventoryPricingOptions{[]PricingOption{}, []PricingOption{}, []PricingOption{}}
	if err := s.DB.SelectContext(ctx, &items.Memberships, `SELECT id,status AS name FROM et_member_status ORDER BY lower(status),id`); err != nil {
		return items, err
	}
	if err := s.DB.SelectContext(ctx, &items.AgeGroups, `SELECT id,age_group AS name FROM et_user_age_groups ORDER BY lower(age_group),id`); err != nil {
		return items, err
	}
	err := s.DB.SelectContext(ctx, &items.Seasons, `SELECT id,season AS name FROM et_seasons WHERE start_day BETWEEN 1 AND 365 AND length BETWEEN 1 AND 365 ORDER BY lower(season),id`)
	return items, err
}
