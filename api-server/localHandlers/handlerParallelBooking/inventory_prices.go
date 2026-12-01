package handlerParallelBooking

import (
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

func (h Handler) inventoryID(w http.ResponseWriter, r *http.Request) int {
	session := h.session(w, r)
	if session == nil {
		return 0
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Inventory administration required")
		return 0
	}
	return helpers.RouteID(w, r)
}

func (h Handler) variants(w http.ResponseWriter, r *http.Request) {
	inventoryID := h.inventoryID(w, r)
	if inventoryID == 0 {
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.store.InventoryVariants(r.Context(), inventoryID)
		respond(w, 200, items, err)
		return
	}
	var variant parallelbooking.InventoryVariant
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&variant)
	variant.Name = strings.TrimSpace(variant.Name)
	if err != nil || decoder.Decode(new(any)) != io.EOF || variant.ID != 0 || len([]rune(variant.Name)) < 1 || len([]rune(variant.Name)) > 200 || strings.ContainsRune(variant.Name, 0) ||
		(variant.MemberOnly && variant.MemberStatusID != nil) || (variant.MemberStatusID != nil && *variant.MemberStatusID < 0) || (variant.ChargingUnit != "night" && variant.ChargingUnit != "day" && variant.ChargingUnit != "week") {
		helpers.WriteError(w, 400, "invalid_variant", "Enter the variant name and an applicable charging unit")
		return
	}
	variant, err = h.store.RegisterInventoryVariant(r.Context(), inventoryID, variant)
	if errors.Is(err, parallelbooking.ErrVariantUnavailable) {
		helpers.WriteError(w, 409, "variant_unavailable", "The name is already used or the charging unit is unavailable for this inventory")
		return
	}
	respond(w, 201, variant, err)
}

func (h Handler) prices(w http.ResponseWriter, r *http.Request) {
	inventoryID := h.inventoryID(w, r)
	if inventoryID == 0 {
		return
	}
	variant, err := strconv.Atoi(mux.Vars(r)["variant"])
	if err != nil || variant <= 0 {
		helpers.WriteError(w, 400, "invalid_variant", "Choose an inventory variant")
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.store.InventoryPrices(r.Context(), inventoryID, variant)
		respond(w, 200, items, err)
		return
	}
	var price struct {
		EffectiveOn string `json:"effective_on"`
		AmountMinor *int64 `json:"amount_minor"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&price)
	effective, dateErr := time.Parse("2006-01-02", price.EffectiveOn)
	if err != nil || decoder.Decode(new(any)) != io.EOF || dateErr != nil || effective.Year() < 1 || price.AmountMinor == nil || *price.AmountMinor < 0 || *price.AmountMinor > 10000000 {
		helpers.WriteError(w, 400, "invalid_price", "Enter an effective date and an amount in NZ cents")
		return
	}
	err = h.store.PublishInventoryPrice(r.Context(), inventoryID, variant, parallelbooking.InventoryPrice{EffectiveOn: price.EffectiveOn, AmountMinor: *price.AmountMinor})
	if errors.Is(err, parallelbooking.ErrPriceExists) {
		helpers.WriteError(w, 409, "price_unavailable", "The price date is already in use or the variant is unavailable")
		return
	}
	respond(w, 204, nil, err)
}

func (h Handler) pricingOptions(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Inventory administration required")
		return
	}
	items, err := h.store.PricingOptions(r.Context())
	respond(w, 200, items, err)
}
