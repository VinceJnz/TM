package handlerParallelBooking

import (
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/authentication"
	"api-server/v2/modelMethods/parallelbooking"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
)

func (h Handler) registerTripInventory(router *mux.Router, base string) {
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/inventory", "bookingV2Organiser", h.tripInventoryAdmin).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/trips/{id:[0-9]+}/inventory", "bookingV2Reservations", h.tripInventoryMember).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/trips/{id:[0-9]+}/inventory-people", "bookingV2Reservations", h.tripInventoryPeople).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/trips/{id:[0-9]+}/inventory-selections", "bookingV2Reservations", h.tripInventorySelections).Methods(http.MethodGet, http.MethodPost)
}

func (h Handler) tripInventorySelections(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trip := helpers.RouteID(w, r)
	if trip == 0 {
		return
	}
	if r.Method == http.MethodGet {
		selected, err := h.store.TripInventorySelections(r.Context(), trip, session.UserID)
		respondReservation(w, 200, selected, err)
		return
	}
	var input struct {
		parallelbooking.TripInventorySelection
		Remove bool `json:"remove,omitempty"`
	}
	if !decodeMembership(w, r, &input) || input.GuestID <= 0 || input.InventoryID <= 0 || input.VariantID <= 0 ||
		input.Units < 1 || input.Units > 10000 || !validStay(input.Arrival, input.Departure) {
		helpers.WriteError(w, 400, "invalid_trip_inventory", "Choose a participant, variant, dates and quantity")
		return
	}
	respondReservation(w, 204, nil, h.store.SaveTripInventorySelection(r.Context(), trip, session.UserID, input.TripInventorySelection, input.Remove))
}

func (h Handler) tripInventoryAdmin(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trip := helpers.RouteID(w, r)
	if trip == 0 {
		return
	}
	anyTrip := session.AccessScope == "any"
	if r.Method == http.MethodGet {
		result, err := h.store.TripInventoryCatalogue(r.Context(), trip, session.UserID, anyTrip)
		respond(w, 200, result, err)
		return
	}
	var input struct {
		parallelbooking.TripInventoryLink
		Remove bool `json:"remove,omitempty"`
	}
	if !decodeMembership(w, r, &input) || input.VariantID <= 0 ||
		(input.Reserve != nil && (input.Remove || input.AllocationID != nil || input.Reserve.Beds < 1 || input.Reserve.Beds > 10000 || !validStay(input.Reserve.Arrival, input.Reserve.Departure))) {
		helpers.WriteError(w, 400, "invalid_trip_inventory", "Choose a variant and valid allocation details")
		return
	}
	if input.Reserve != nil {
		grant, err := (authentication.Store{DB: h.app.Db}).Capability(r.Context(), session.UserID, "bookingV2Inventory", http.MethodPost)
		if err != nil || grant.AccessScope != "any" {
			helpers.WriteError(w, 403, "inventory_allocation_forbidden", "Inventory administration access is required to reserve lodge beds")
			return
		}
	}
	err := h.store.ChangeTripInventory(r.Context(), trip, session.UserID, anyTrip, input.TripInventoryLink, input.Remove)
	switch {
	case errors.Is(err, parallelbooking.ErrAllocationDates):
		helpers.WriteError(w, 400, "invalid_allocation_dates", "The selected nights must fall within the trip dates")
	case errors.Is(err, parallelbooking.ErrLodgeCapacity):
		helpers.WriteError(w, 409, "stock_unavailable", "There are insufficient unallocated beds for these nights")
	case errors.Is(err, parallelbooking.ErrVariantUnavailable):
		helpers.WriteError(w, 400, "invalid_trip_inventory", "Choose available stock and active age and membership options")
	default:
		respond(w, 204, nil, err)
	}
}

func (h Handler) tripInventoryMember(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trip := helpers.RouteID(w, r)
	if trip == 0 {
		return
	}
	q := r.URL.Query()
	guest, err := strconv.Atoi(q.Get("guest"))
	arrival, departure := q.Get("arrival"), q.Get("departure")
	if err != nil || guest < 1 || !validStay(arrival, departure) {
		helpers.WriteError(w, 400, "invalid_trip_inventory", "Choose a participant and valid booking dates")
		return
	}
	options, err := h.store.TripInventoryOptions(r.Context(), trip, session.UserID, guest, arrival, departure)
	respond(w, 200, options, err)
}

func (h Handler) tripInventoryPeople(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trip := helpers.RouteID(w, r)
	if trip == 0 {
		return
	}
	people, err := h.store.TripInventoryPeople(r.Context(), trip, session.UserID)
	respond(w, 200, people, err)
}

func validStay(arrival, departure string) bool {
	from, fromErr := time.Parse("2006-01-02", arrival)
	to, toErr := time.Parse("2006-01-02", departure)
	return fromErr == nil && toErr == nil && from.Year() >= 1 && to.After(from) && to.Sub(from) <= 366*24*time.Hour
}
