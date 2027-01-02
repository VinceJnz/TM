package tm2catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	store "api-server/v2/modelMethods/tm2catalogue"
)

var ErrInvalidProduct = errors.New("invalid catalogue product")

type Service struct{ Store store.Store }

func (s Service) Create(ctx context.Context, input store.CreateProduct) (int64, error) {
	if err := validate(&input); err != nil {
		return 0, err
	}
	return s.Store.Create(ctx, input)
}

func validate(input *store.CreateProduct) error {
	input.Name = strings.TrimSpace(input.Name)
	if len(input.Name) == 0 || len(input.Name) > 255 || !normalizeObject(&input.Data) {
		return fmt.Errorf("%w: check the product name and data object", ErrInvalidProduct)
	}
	if (input.Visibility != "authenticated" && input.Visibility != "restricted") ||
		(input.Visibility == "restricted") != (len(input.GroupIDs) > 0) {
		return fmt.Errorf("%w: restricted products need at least one group", ErrInvalidProduct)
	}
	if len(input.Variants) == 0 {
		return fmt.Errorf("%w: add at least one variant", ErrInvalidProduct)
	}
	for i := range input.StockPools {
		pool := &input.StockPools[i]
		pool.Name = strings.TrimSpace(pool.Name)
		if len(pool.Name) == 0 || len(pool.Name) > 255 || pool.Quantity < 0 ||
			(pool.Unit != "bed_night" && pool.Unit != "item_day" && pool.Unit != "item") {
			return fmt.Errorf("%w: stock pool %d has an invalid name, quantity or unit", ErrInvalidProduct, i+1)
		}
	}
	membershipAges := make(map[int32]int)
	for i := range input.Variants {
		if err := validateVariant(&input.Variants[i], input.StockPools); err != nil {
			return fmt.Errorf("%w: variant %d %s", ErrInvalidProduct, i+1, err.Error())
		}
		if input.Variants[i].ChargeUnit == "membership_term" {
			for _, rate := range input.Variants[i].Rates {
				if previous, ok := membershipAges[rate.AgeGroupID]; ok && previous != i {
					return fmt.Errorf("%w: choose one membership fee per age group", ErrInvalidProduct)
				}
				membershipAges[rate.AgeGroupID] = i
			}
		}
	}
	return nil
}

func validateVariant(variant *store.Variant, pools []store.StockPool) error {
	variant.Name = strings.TrimSpace(variant.Name)
	variant.StockCode = strings.TrimSpace(variant.StockCode)
	if len(variant.Name) == 0 || len(variant.Name) > 255 || len(variant.StockCode) == 0 ||
		len(variant.StockCode) > 255 || variant.PriceMinor < 0 || variant.Currency != "NZD" || !normalizeObject(&variant.Data) {
		return errors.New("needs a name, stock code, non-negative NZD price and valid data object")
	}
	expectedUnit, stocked := map[string]string{"night": "bed_night", "day": "item_day", "once": "item"}[variant.ChargeUnit]
	if stocked {
		if variant.PoolNumber < 1 || variant.PoolNumber > len(pools) || pools[variant.PoolNumber-1].Unit != expectedUnit {
			return errors.New("needs a stock pool matching its charging unit")
		}
	} else if variant.ChargeUnit != "membership_term" || variant.PoolNumber != 0 {
		return errors.New("has an invalid charging unit or stock pool")
	}
	for _, rate := range variant.Rates {
		if rate.AgeGroupID <= 0 || rate.IsMember == nil {
			return errors.New("has an incomplete eligibility rate")
		}
	}
	return nil
}

func normalizeObject(value *json.RawMessage) bool {
	raw := bytes.TrimSpace(*value)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		*value = json.RawMessage(`{}`)
		return true
	}
	return raw[0] == '{' && json.Valid(raw)
}
