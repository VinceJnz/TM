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

type inventoryRateInput struct {
	EffectiveOn    string `json:"effective_on"`
	AmountMinor    *int64 `json:"amount_minor"`
	Draft          bool   `json:"draft"`
	SeasonStartDay *int   `json:"season_start_day"`
	SeasonLength   *int   `json:"season_length"`
}

func (input inventoryRateInput) price(requireDate bool) (parallelbooking.InventoryPrice, bool) {
	if input.AmountMinor == nil {
		return parallelbooking.InventoryPrice{}, false
	}
	price := parallelbooking.InventoryPrice{EffectiveOn: input.EffectiveOn, AmountMinor: *input.AmountMinor,
		Draft: input.Draft, SeasonStartDay: input.SeasonStartDay, SeasonLength: input.SeasonLength}
	return price, validInventoryRate(price, requireDate)
}

type inventoryVariantInput struct {
	parallelbooking.InventoryVariant
	InitialPrice *inventoryRateInput `json:"initial_price"`
}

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
	var input inventoryVariantInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&input)
	variant := input.InventoryVariant
	variant.Name = strings.TrimSpace(variant.Name)
	variant.SKU = strings.TrimSpace(variant.SKU)
	if err != nil || decoder.Decode(new(any)) != io.EOF || variant.Version != 0 || !validVariant(variant) {
		helpers.WriteError(w, 400, "invalid_variant", "Enter a description and a valid charging unit.")
		return
	}
	if input.InitialPrice != nil {
		price, valid := input.InitialPrice.price(false)
		if !valid {
			helpers.WriteError(w, 400, "invalid_price", "Enter a valid initial price and both seasonal dates if applicable.")
			return
		}
		variant.InitialPrice = &price
	}
	variant, err = h.store.RegisterInventoryVariant(r.Context(), inventoryID, variant)
	respondVariant(w, 201, variant, err)
}

func validVariant(variant parallelbooking.InventoryVariant) bool {
	choices := strings.TrimSpace(string(variant.DescriptionChoices))
	return variant.ID == 0 && variant.AmountMinor == nil && variant.Name != "" && len([]rune(variant.Name)) <= 200 &&
		!strings.ContainsRune(variant.Name, 0) && !(variant.MemberOnly && variant.MemberStatusID != nil) &&
		len([]rune(variant.SKU)) <= 80 && !strings.ContainsAny(variant.SKU, "\x00\r\n") &&
		(choices == "" || (len(choices) <= 2048 && strings.HasPrefix(choices, "{"))) &&
		(variant.ChargingUnit == "night" || variant.ChargingUnit == "day" || variant.ChargingUnit == "week")
}

func respondVariant(w http.ResponseWriter, status int, item any, err error) {
	switch {
	case errors.Is(err, parallelbooking.ErrVariantName):
		helpers.WriteError(w, 409, "variant_name_taken", "This offering already has a variant with that name.")
	case errors.Is(err, parallelbooking.ErrVariantSKU):
		helpers.WriteError(w, 409, "variant_sku_taken", "This SKU is already in use.")
	case errors.Is(err, parallelbooking.ErrInventorySeasonRange):
		helpers.WriteError(w, 422, "season_range_required", "Enter the seasonal rate’s start and end dates.")
	case errors.Is(err, parallelbooking.ErrVariantUnavailable):
		helpers.WriteError(w, 409, "variant_unavailable", "Check that the charging unit applies to this offering and that its eligibility choices are available.")
	case errors.Is(err, parallelbooking.ErrStaleInventory):
		helpers.WriteError(w, 409, "stale_record", "This variant changed. Reload it before saving.")
	case errors.Is(err, parallelbooking.ErrVariantInUse):
		helpers.WriteError(w, 409, "variant_in_use", "Existing reservations protect the eligibility rules. Existing reservations or published rates protect the charging unit. Add a new variant to change those terms.")
	default:
		respond(w, status, item, err)
	}
}

func (h Handler) changeVariant(w http.ResponseWriter, r *http.Request) {
	id := h.inventoryID(w, r)
	if id == 0 {
		return
	}
	variantID, err := strconv.Atoi(mux.Vars(r)["variant"])
	if err != nil || variantID <= 0 {
		helpers.WriteError(w, 400, "invalid_variant", "Choose an inventory variant.")
		return
	}
	var form parallelbooking.InventoryVariant
	if r.Method == http.MethodDelete {
		form.Version, _ = strconv.Atoi(r.URL.Query().Get("version"))
	} else {
		ok := decodeMembership(w, r, &form)
		form.Name = strings.TrimSpace(form.Name)
		form.SKU = strings.TrimSpace(form.SKU)
		if !ok || form.InitialPrice != nil || !validVariant(form) {
			helpers.WriteError(w, 400, "invalid_variant", "Enter a description and a valid charging unit.")
			return
		}
	}
	respondVariant(w, 204, nil, h.store.ChangeInventoryVariant(r.Context(), id, variantID, form, r.Method == http.MethodDelete))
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
	var price inventoryRateInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&price)
	if err != nil || decoder.Decode(new(any)) != io.EOF {
		helpers.WriteError(w, 400, "invalid_price", "Enter an effective date and an amount in NZ cents")
		return
	}
	rate, valid := price.price(true)
	if !valid {
		helpers.WriteError(w, 400, "invalid_price", "Enter a valid effective date, price, and both seasonal dates if applicable.")
		return
	}
	err = h.store.PublishInventoryPrice(r.Context(), inventoryID, variant, rate)
	if errors.Is(err, parallelbooking.ErrInventorySeasonRange) {
		helpers.WriteError(w, 422, "season_range_required", "Enter the seasonal rate’s start and end dates.")
		return
	}
	if errors.Is(err, parallelbooking.ErrVariantUnavailable) {
		helpers.WriteError(w, 404, "variant_unavailable", "This inventory variant is unavailable.")
		return
	}
	if errors.Is(err, parallelbooking.ErrPriceExists) {
		helpers.WriteError(w, 409, "price_unavailable", "The price date is already in use or the variant is unavailable")
		return
	}
	respond(w, 204, nil, err)
}

func validInventoryRate(rate parallelbooking.InventoryPrice, requireDate bool) bool {
	if requireDate || rate.EffectiveOn != "" {
		effective, err := time.Parse("2006-01-02", rate.EffectiveOn)
		if err != nil || effective.Year() < 1 {
			return false
		}
	}
	start, length := rate.SeasonStartDay, rate.SeasonLength
	return rate.AmountMinor >= 0 && rate.AmountMinor <= 10000000 &&
		(start == nil && length == nil || start != nil && length != nil && *start >= 1 && *start <= 365 && *length >= 1 && *length <= 365)
}

func (h Handler) changeInventoryDraft(w http.ResponseWriter, r *http.Request) {
	id := h.inventoryID(w, r)
	if id == 0 {
		return
	}
	vars := mux.Vars(r)
	variant, variantErr := strconv.Atoi(vars["variant"])
	date, dateErr := time.Parse("2006-01-02", vars["date"])
	if variantErr != nil || variant <= 0 || dateErr != nil || date.Year() < 1 {
		helpers.WriteError(w, 400, "invalid_price", "Choose a draft rate.")
		return
	}
	err := h.store.ChangeDraftInventoryRate(r.Context(), id, variant, vars["date"], r.Method == http.MethodPost)
	if errors.Is(err, parallelbooking.ErrInventoryDraft) {
		helpers.WriteError(w, 409, "price_not_draft", "Only a draft rate can be published or deleted.")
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
