package handlerParallelBooking

import (
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

func (h Handler) registerReservations(router *mux.Router, base string) {
	const resource = "bookingV2Reservations"
	helpers.CapabilityRoute(router, base, resource, h.reservations).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/inventory", resource, h.reservationInventory).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}/variants", resource, h.reservationVariants).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/allocations", resource, h.reservationAllocations).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}", resource, h.confirmReservation).Methods(http.MethodPost, http.MethodDelete)
}

func (h Handler) reservations(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.store.ListReservations(r.Context(), session.UserID)
		respond(w, 200, items, err)
		return
	}
	var input parallelbooking.ReservationRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&input)
	from, fromErr := time.Parse("2006-01-02", input.Arrival)
	to, toErr := time.Parse("2006-01-02", input.Departure)
	if err != nil || decoder.Decode(new(any)) != io.EOF || input.InventoryID <= 0 || input.VariantID <= 0 || input.Units < 1 || input.Units > 10000 ||
		(input.TripID != nil && *input.TripID <= 0) || (input.AllocationID != nil && *input.AllocationID <= 0) ||
		fromErr != nil || toErr != nil || from.Year() < 1 || !to.After(from) || to.Sub(from) > 366*24*time.Hour {
		helpers.WriteError(w, 400, "invalid_reservation", "Choose valid stock, variant, dates and quantity")
		return
	}
	item, err := h.store.QuoteInventory(r.Context(), session.UserID, input)
	respondReservation(w, 201, item, err)
}

func (h Handler) reservationInventory(w http.ResponseWriter, r *http.Request) {
	if h.session(w, r) == nil {
		return
	}
	items, err := h.store.ListInventory(r.Context())
	respond(w, 200, items, err)
}

func (h Handler) reservationVariants(w http.ResponseWriter, r *http.Request) {
	if h.session(w, r) == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	items, err := h.store.InventoryVariants(r.Context(), id)
	respond(w, 200, items, err)
}

func (h Handler) reservationAllocations(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	items, err := h.store.MemberAllocations(r.Context(), session.UserID)
	respond(w, 200, items, err)
}

func (h Handler) confirmReservation(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	if r.Method == http.MethodDelete {
		respondReservation(w, 204, nil, h.store.CancelReservation(r.Context(), id, session.UserID))
		return
	}
	respondReservation(w, 204, nil, h.store.ConfirmFreeReservation(r.Context(), id, session.UserID))
}

func respondReservation(w http.ResponseWriter, status int, result any, err error) {
	switch {
	case errors.Is(err, parallelbooking.ErrUnavailable):
		helpers.WriteError(w, 404, "reservation_unavailable", "Reservation or selected stock is unavailable")
	case errors.Is(err, parallelbooking.ErrReservationCapacity):
		helpers.WriteError(w, 409, "stock_unavailable", "There is insufficient stock for the selected dates")
	case errors.Is(err, parallelbooking.ErrPriceMissing):
		helpers.WriteError(w, 409, "price_missing", "The selected variant has no price for one or more dates")
	case errors.Is(err, parallelbooking.ErrReservationClosed):
		helpers.WriteError(w, 409, "reservation_closed", "This reservation is no longer open")
	case errors.Is(err, parallelbooking.ErrPaymentRequired):
		helpers.WriteError(w, 409, "payment_required", "This reservation requires payment")
	default:
		respond(w, status, result, err)
	}
}
