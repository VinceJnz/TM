package handlerParallelBooking

import (
	"errors"
	"net/http"
	"strconv"

	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"github.com/gorilla/mux"
)

func (h Handler) registerPricing(router *mux.Router, base string) {
	helpers.CapabilityRoute(router, base+"/inventory/pricing", "bookingV2Inventory", h.inventoryPricing).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/membership-admin/pricing", "bookingV2MembershipAdmin", h.membershipPricing).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/organiser/pricing", "bookingV2Organiser", h.tripPricing).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/variants/{variant:[0-9]+}/prices", "bookingV2Organiser", h.tripPrices).Methods(http.MethodGet, http.MethodPost)
}

func pricingOffset(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("offset")
	if raw == "" {
		return 0, true
	}
	offset, err := strconv.Atoi(raw)
	if err != nil || offset < 0 || offset > 1000000 {
		helpers.WriteError(w, 400, "invalid_offset", "Choose a valid page")
		return 0, false
	}
	return offset, true
}

func (h Handler) inventoryPricing(w http.ResponseWriter, r *http.Request) {
	if session := h.session(w, r); session == nil {
		return
	} else if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Inventory administration required")
		return
	}
	category, err := strconv.Atoi(r.URL.Query().Get("category"))
	if err != nil || category <= 0 {
		helpers.WriteError(w, 400, "invalid_category", "Choose an inventory category")
		return
	}
	if offset, ok := pricingOffset(w, r); ok {
		rows, err := h.store.InventoryPricing(r.Context(), category, offset)
		respond(w, 200, rows, err)
	}
}

func (h Handler) membershipPricing(w http.ResponseWriter, r *http.Request) {
	if !h.membershipAdmin(w, r) {
		return
	}
	if offset, ok := pricingOffset(w, r); ok {
		rows, err := h.store.MembershipPricing(r.Context(), offset)
		respond(w, 200, rows, err)
	}
}

func (h Handler) tripPricing(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if offset, ok := pricingOffset(w, r); ok {
		rows, err := h.store.TripPricing(r.Context(), session.UserID, session.AccessScope == "any", offset)
		respond(w, 200, rows, err)
	}
}

func (h Handler) tripPrices(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	variant, err := strconv.Atoi(mux.Vars(r)["variant"])
	if err != nil || variant <= 0 {
		helpers.WriteError(w, 400, "invalid_variant", "Choose an entry variant")
		return
	}
	anyTrip := session.AccessScope == "any"
	if r.Method == http.MethodGet {
		prices, err := h.store.TripPrices(r.Context(), id, variant, session.UserID, anyTrip)
		respond(w, 200, prices, err)
		return
	}
	var input membershipPriceWrite
	valid := decodeMembership(w, r, &input)
	price, validPrice := input.price()
	if !valid || !validPrice {
		helpers.WriteError(w, 400, "invalid_price", "Enter an effective date and a valid price")
		return
	}
	err = h.store.PublishTripPrice(r.Context(), id, variant, session.UserID, anyTrip, price)
	if errors.Is(err, parallelbooking.ErrPriceExists) {
		helpers.WriteError(w, 409, "price_unavailable", "That variant already has a rate for this effective date")
		return
	}
	respond(w, 204, nil, err)
}
