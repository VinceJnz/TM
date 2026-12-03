package parallelbooking

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type InventoryVariant struct {
	DescriptionChoices json.RawMessage `json:"description_choices,omitempty" db:"description_choices"`
	SKU                string          `json:"sku,omitempty"`
	InitialPrice       *InventoryPrice `json:"initial_price,omitempty" db:"-"`
	MemberStatusID     *int            `json:"member_status_id,omitempty" db:"member_status_id"`
	AgeGroupID         *int            `json:"age_group_id,omitempty" db:"age_group_id"`
	SeasonID           *int            `json:"season_id,omitempty" db:"season_id"`
	ID                 int             `json:"id"`
	Name               string          `json:"name"`
	ChargingUnit       string          `json:"charging_unit" db:"charging_unit"`
	MemberOnly         bool            `json:"member_only" db:"member_only"`
	AmountMinor        *int64          `json:"amount_minor,omitempty" db:"amount_minor"`
	Version            int             `json:"version,omitempty"`
}

func (s Store) InventoryVariantsAt(ctx context.Context, inventoryID int, start string) ([]InventoryVariant, error) {
	items := []InventoryVariant{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT v.id,v.name,v.charging_unit,v.member_only,v.member_status_id,v.age_group_id,v.season_id,COALESCE(v.sku,'') AS sku,
 (SELECT p.amount_minor FROM booking_v2.at_inventory_variant_prices p WHERE p.variant_id=v.id AND p.published AND p.effective_on<=$2::date
  AND (v.season_id IS NULL OR p.season_start_day IS NOT NULL)
  AND booking_v2.inventory_rate_covers($2::date,p.season_start_day,p.season_length)
  ORDER BY p.effective_on DESC LIMIT 1) AS amount_minor
 FROM booking_v2.at_inventory_variants v WHERE v.inventory_id=$1 AND NOT v.retired ORDER BY lower(v.name),v.id LIMIT 100`), inventoryID, start)
	return items, err
}

type InventoryPrice struct {
	EffectiveOn    string `json:"effective_on" db:"effective_on"`
	AmountMinor    int64  `json:"amount_minor" db:"amount_minor"`
	Draft          bool   `json:"draft,omitempty"`
	SeasonStartDay *int   `json:"season_start_day,omitempty" db:"season_start_day"`
	SeasonLength   *int   `json:"season_length,omitempty" db:"season_length"`
}

var ErrVariantUnavailable = errors.New("inventory variant unavailable for the selected stock")
var ErrPriceExists = errors.New("a price already starts on that date")
var ErrInventoryDraft = errors.New("only a draft price can be changed or deleted")
var ErrInventorySeasonRange = errors.New("a seasonal rate requires a start and end date")
var ErrVariantInUse = errors.New("booking history protects the variant's eligibility and charging unit")
var ErrVariantName = errors.New("inventory variant name already exists")
var ErrVariantSKU = errors.New("inventory variant SKU already exists")

const variantColumns = `id,name,charging_unit,member_only,member_status_id,age_group_id,season_id,version,COALESCE(sku,'') AS sku,COALESCE(description_choices,'null'::jsonb) AS description_choices`
const validVariantOptions = `((kind='lodge' AND $3='night') OR (kind='equipment' AND $3 IN ('day','week')))
 AND ($5::integer IS NULL OR EXISTS(SELECT 1 FROM et_member_status WHERE id=$5))
 AND ($6::integer IS NULL OR EXISTS(SELECT 1 FROM et_user_age_groups WHERE id=$6))
 AND ($7::integer IS NULL OR EXISTS(SELECT 1 FROM et_seasons WHERE id=$7))`

func (s Store) InventoryVariants(ctx context.Context, inventoryID int) ([]InventoryVariant, error) {
	return s.inventoryVariants(ctx, inventoryID, true)
}

func (s Store) MemberInventoryVariants(ctx context.Context, inventoryID int) ([]InventoryVariant, error) {
	return s.inventoryVariants(ctx, inventoryID, false)
}

func (s Store) inventoryVariants(ctx context.Context, inventoryID int, admin bool) ([]InventoryVariant, error) {
	items := []InventoryVariant{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT `+variantColumns+` FROM booking_v2.at_inventory_variants v
 WHERE inventory_id=$1 AND NOT retired AND ($2 OR EXISTS (SELECT 1 FROM booking_v2.at_inventory_variant_prices p WHERE p.variant_id=v.id AND p.published))
 ORDER BY lower(name),id LIMIT 100`), inventoryID, admin)
	return items, err
}

func (s Store) RegisterInventoryVariant(ctx context.Context, inventoryID int, in InventoryVariant) (InventoryVariant, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return InventoryVariant{}, err
	}
	defer tx.Rollback()
	if err := s.lockInventory(ctx, tx, inventoryID); err != nil {
		return InventoryVariant{}, err
	}
	var saved InventoryVariant
	err = tx.GetContext(ctx, &saved, s.query(`INSERT INTO booking_v2.at_inventory_variants(inventory_id,name,charging_unit,member_only,member_status_id,age_group_id,season_id,sku,description_choices)
 SELECT id,$2,$3,$4,$5,$6,$7,NULLIF($8::text,''),NULLIF($9::text,'')::jsonb FROM booking_v2.at_inventory WHERE id=$1 AND NOT retired
 AND `+validVariantOptions+` RETURNING `+variantColumns), inventoryID, in.Name, in.ChargingUnit, in.MemberOnly, in.MemberStatusID, in.AgeGroupID, in.SeasonID, in.SKU, string(in.DescriptionChoices))
	if errors.Is(err, ErrUnavailable) {
		return InventoryVariant{}, ErrVariantUnavailable
	}
	if err != nil {
		return InventoryVariant{}, inventoryVariantError(err)
	}
	if in.InitialPrice != nil {
		if err := s.insertInventoryRate(ctx, tx, saved.ID, in.SeasonID != nil, *in.InitialPrice); err != nil {
			return InventoryVariant{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return InventoryVariant{}, err
	}
	return saved, nil
}

func inventoryVariantError(err error) error {
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		if pg.Constraint == "inventory_variant_sku_unique" {
			return ErrVariantSKU
		}
		return ErrVariantName
	}
	return err
}

func (s Store) lockInventory(ctx context.Context, tx *sqlx.Tx, id int) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),$2)`, s.Schema+":inventory", id)
	return err
}

func (s Store) ChangeInventoryVariant(ctx context.Context, inventoryID, variantID int, in InventoryVariant, remove bool) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.lockInventory(ctx, tx, inventoryID); err != nil {
		return err
	}
	var saved int
	if remove {
		err = tx.GetContext(ctx, &saved, s.query(`UPDATE booking_v2.at_inventory_variants SET retired=true,version=version+1
 WHERE inventory_id=$1 AND id=$2 AND version=$3 AND NOT retired RETURNING id`), inventoryID, variantID, in.Version)
	} else {
		var allowed bool
		err = tx.GetContext(ctx, &allowed, s.query(`SELECT EXISTS(SELECT 1 FROM booking_v2.at_inventory WHERE id=$1 AND `+validVariantOptions+`) WHERE $2::text IS NOT NULL AND $4::boolean IS NOT NULL`),
			inventoryID, in.Name, in.ChargingUnit, in.MemberOnly, in.MemberStatusID, in.AgeGroupID, in.SeasonID)
		if err != nil {
			return err
		}
		if !allowed {
			return ErrVariantUnavailable
		}
		var locked bool
		err = tx.GetContext(ctx, &locked, s.query(`SELECT
 ((charging_unit IS DISTINCT FROM $3 OR member_only IS DISTINCT FROM $4 OR member_status_id IS DISTINCT FROM $5
   OR age_group_id IS DISTINCT FROM $6 OR season_id IS DISTINCT FROM $7) AND
   EXISTS(SELECT 1 FROM booking_v2.at_booking_orders WHERE inventory_id=$1 AND variant_id=$2))
 OR (charging_unit IS DISTINCT FROM $3 AND EXISTS(SELECT 1 FROM booking_v2.at_inventory_variant_prices WHERE variant_id=$2 AND published))
 FROM booking_v2.at_inventory_variants WHERE inventory_id=$1 AND id=$2 AND version=$8 AND NOT retired`), inventoryID, variantID, in.ChargingUnit, in.MemberOnly, in.MemberStatusID, in.AgeGroupID, in.SeasonID, in.Version)
		if locked {
			return ErrVariantInUse
		}
		if err == nil {
			err = tx.GetContext(ctx, &saved, s.query(`UPDATE booking_v2.at_inventory_variants SET name=$2,charging_unit=$3,member_only=$4,
 member_status_id=$5,age_group_id=$6,season_id=$7,sku=NULLIF($10::text,''),description_choices=NULLIF($11::text,'')::jsonb,
 version=version+1 WHERE inventory_id=$1 AND id=$8 AND version=$9 AND NOT retired RETURNING id`),
				inventoryID, in.Name, in.ChargingUnit, in.MemberOnly, in.MemberStatusID, in.AgeGroupID, in.SeasonID, variantID, in.Version, in.SKU, string(in.DescriptionChoices))
		}
	}
	if errors.Is(err, ErrUnavailable) {
		return ErrStaleInventory
	}
	if err != nil {
		return inventoryVariantError(err)
	}
	return tx.Commit()
}

func (s Store) InventoryPrices(ctx context.Context, inventoryID, variantID int) ([]InventoryPrice, error) {
	items := []InventoryPrice{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT p.effective_on::text AS effective_on,p.amount_minor,NOT p.published AS draft,p.season_start_day,p.season_length
 FROM booking_v2.at_inventory_variant_prices p JOIN booking_v2.at_inventory_variants v ON v.id=p.variant_id
 WHERE v.inventory_id=$1 AND v.id=$2 ORDER BY p.effective_on DESC LIMIT 100`), inventoryID, variantID)
	return items, err
}

func (s Store) PublishInventoryPrice(ctx context.Context, inventoryID, variantID int, price InventoryPrice) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockInventory(ctx, tx, inventoryID); err != nil {
		return err
	}
	var seasonal bool
	err = tx.GetContext(ctx, &seasonal, s.query(`SELECT season_id IS NOT NULL FROM booking_v2.at_inventory_variants WHERE inventory_id=$1 AND id=$2 AND NOT retired`), inventoryID, variantID)
	if errors.Is(err, ErrUnavailable) {
		return ErrVariantUnavailable
	}
	if err != nil {
		return err
	}
	if err := s.insertInventoryRate(ctx, tx, variantID, seasonal, price); err != nil {
		return err
	}
	return tx.Commit()
}

func (s Store) insertInventoryRate(ctx context.Context, tx *sqlx.Tx, variantID int, seasonal bool, price InventoryPrice) error {
	if seasonal && price.SeasonStartDay == nil {
		return ErrInventorySeasonRange
	}
	result, err := tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_inventory_variant_prices(variant_id,effective_on,amount_minor,published,season_start_day,season_length)
 VALUES($1,COALESCE(NULLIF($2::text,'')::date,`+nzToday+`),$3,NOT $4::boolean,$5,$6)
 ON CONFLICT DO NOTHING`), variantID, price.EffectiveOn, price.AmountMinor, price.Draft, price.SeasonStartDay, price.SeasonLength)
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

func (s Store) ChangeDraftInventoryRate(ctx context.Context, inventoryID, variantID int, date string, publish bool) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockInventory(ctx, tx, inventoryID); err != nil {
		return err
	}
	query := `DELETE FROM booking_v2.at_inventory_variant_prices p USING booking_v2.at_inventory_variants v`
	if publish {
		query = `UPDATE booking_v2.at_inventory_variant_prices p SET published=true FROM booking_v2.at_inventory_variants v`
	}
	var id int
	err = tx.GetContext(ctx, &id, s.query(query+` WHERE p.variant_id=v.id AND v.inventory_id=$1 AND v.id=$2
   AND p.effective_on=$3::date AND NOT p.published AND (NOT $4 OR (NOT v.retired AND (v.season_id IS NULL OR p.season_start_day IS NOT NULL)))
 RETURNING p.variant_id`), inventoryID, variantID, date, publish)
	if errors.Is(err, ErrUnavailable) {
		return ErrInventoryDraft
	}
	if err != nil {
		return err
	}
	return tx.Commit()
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
	err := s.DB.SelectContext(ctx, &items.Seasons, `SELECT id,season AS name FROM et_seasons ORDER BY lower(season),id`)
	return items, err
}
