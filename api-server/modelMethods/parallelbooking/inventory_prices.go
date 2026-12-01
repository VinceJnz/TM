package parallelbooking

import (
	"context"
	"errors"
)

type InventoryVariant struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	ChargingUnit string `json:"charging_unit" db:"charging_unit"`
	MemberOnly   bool   `json:"member_only" db:"member_only"`
}

type InventoryPrice struct {
	EffectiveOn string `json:"effective_on" db:"effective_on"`
	AmountMinor int64  `json:"amount_minor" db:"amount_minor"`
}

var ErrVariantUnavailable = errors.New("inventory variant unavailable for the selected stock")
var ErrPriceExists = errors.New("a price already starts on that date")

func (s Store) InventoryVariants(ctx context.Context, inventoryID int) ([]InventoryVariant, error) {
	items := []InventoryVariant{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT id,name,charging_unit,member_only FROM booking_v2.at_inventory_variants
 WHERE inventory_id=$1 ORDER BY lower(name),id LIMIT 100`), inventoryID)
	return items, err
}

func (s Store) RegisterInventoryVariant(ctx context.Context, inventoryID int, in InventoryVariant) (InventoryVariant, error) {
	err := s.DB.GetContext(ctx, &in, s.query(`INSERT INTO booking_v2.at_inventory_variants(inventory_id,name,charging_unit,member_only)
 SELECT id,$2,$3,$4 FROM booking_v2.at_inventory WHERE id=$1
 AND ((kind='lodge' AND $3='night') OR (kind='equipment' AND $3 IN ('day','week')))
 ON CONFLICT DO NOTHING RETURNING id,name,charging_unit,member_only`), inventoryID, in.Name, in.ChargingUnit, in.MemberOnly)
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
