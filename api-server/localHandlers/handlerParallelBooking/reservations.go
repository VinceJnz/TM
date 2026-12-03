package handlerParallelBooking

import (
	"api-server/v2/app/services/inventorycheckout"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"api-server/v2/models"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

func (h Handler) registerReservations(router *mux.Router, base string) {
	const resource = "bookingV2Reservations"
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}/quote", resource, h.inventoryQuoteLines).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}/checkout", resource, h.checkoutReservation).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}/reconcile", resource, h.reconcileReservation).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base, resource, h.reservations).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/inventory", resource, h.reservationInventory).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/categories", resource, h.reservationCategories).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}/variants", resource, h.reservationVariants).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/allocations", resource, h.reservationAllocations).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}", resource, h.confirmReservation).Methods(http.MethodPost, http.MethodDelete)
}

func (h Handler) reservationCategories(w http.ResponseWriter, r *http.Request) {
	if h.session(w, r) != nil {
		h.writeInventoryCategories(w, r)
	}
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
	input.VoucherCode = strings.ToUpper(strings.TrimSpace(input.VoucherCode))
	from, fromErr := time.Parse("2006-01-02", input.Arrival)
	to, toErr := time.Parse("2006-01-02", input.Departure)
	if err != nil || decoder.Decode(new(any)) != io.EOF || input.InventoryID <= 0 || input.VariantID <= 0 || input.Units < 1 || input.Units > 10000 || (input.VoucherCode != "" && !inventoryVoucherCode.MatchString(input.VoucherCode)) ||
		(input.TripID != nil && *input.TripID <= 0) || (input.AllocationID != nil && *input.AllocationID <= 0) ||
		(input.GuestID != nil && (*input.GuestID <= 0 || input.TripID == nil)) ||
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
	category := 0
	if raw := r.URL.Query().Get("category"); raw != "" {
		var err error
		category, err = strconv.Atoi(raw)
		if err != nil || category <= 0 {
			helpers.WriteError(w, 400, "invalid_category", "Choose a booking category")
			return
		}
	}
	items, err := h.store.BookableInventory(r.Context(), category)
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
	start := r.URL.Query().Get("starts_on")
	if start == "" {
		items, err := h.store.MemberInventoryVariants(r.Context(), id)
		respond(w, 200, items, err)
		return
	}
	if date, err := time.Parse("2006-01-02", start); err != nil || date.Year() < 1 {
		helpers.WriteError(w, 400, "invalid_start", "Choose a valid start date")
		return
	}
	items, err := h.store.InventoryVariantsAt(r.Context(), id, start)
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
	h.confirmOrder(w, r, false)
}
func (h Handler) confirmOrder(w http.ResponseWriter, r *http.Request, membership bool) {
	session, id := h.ownedOrder(w, r, membership)
	if session == nil {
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
	case errors.Is(err, parallelbooking.ErrTripFull), errors.Is(err, parallelbooking.ErrParticipants), errors.Is(err, parallelbooking.ErrAcknowledgement):
		respond(w, status, result, err)
	case errors.Is(err, parallelbooking.ErrMembershipCoverage):
		helpers.WriteError(w, 409, "membership_coverage", "The selected people or dates are ineligible or overlap existing coverage")
	case errors.Is(err, parallelbooking.ErrInventoryVoucher):
		helpers.WriteError(w, 409, "voucher_unavailable", "This voucher is unavailable for the selected variant")
	case errors.Is(err, parallelbooking.ErrInventoryCheckout):
		helpers.WriteError(w, 409, "checkout_unavailable", "Checkout is unavailable. Check payment status or request a new price review.")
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

func (h Handler) checkoutReservation(w http.ResponseWriter, r *http.Request) {
	h.checkoutOrder(w, r, false)
}
func (h Handler) checkoutOrder(w http.ResponseWriter, r *http.Request, membership bool) {
	session, id := h.ownedOrder(w, r, membership)
	if session == nil {
		return
	}
	if h.app.PaymentSvc == nil || h.app.PaymentSvc.Client == nil {
		helpers.WriteError(w, 503, "provider_unavailable", "Payment service is unavailable")
		return
	}
	payment := inventorycheckout.Service{Store: h.store, Provider: h.app.PaymentSvc}
	origin := strings.TrimSuffix(h.app.PaymentSvc.Domain, h.app.Settings.APIprefix)
	page := "/#/bookingv2reservations"
	if membership {
		page = "/#/bookingv2membership"
	}
	url, err := payment.Start(r.Context(), id, session.UserID, session.Email, origin+page)
	respondReservation(w, 200, map[string]string{"checkout_url": url}, err)
}

func (h Handler) reconcileReservation(w http.ResponseWriter, r *http.Request) {
	h.reconcileOrder(w, r, false)
}
func (h Handler) reconcileOrder(w http.ResponseWriter, r *http.Request, membership bool) {
	session, id := h.ownedOrder(w, r, membership)
	if session == nil {
		return
	}
	if h.app.PaymentSvc == nil || h.app.PaymentSvc.Client == nil {
		helpers.WriteError(w, 503, "provider_unavailable", "Payment service is unavailable")
		return
	}
	payment := inventorycheckout.Service{Store: h.store, Provider: h.app.PaymentSvc}
	state, err := payment.Reconcile(r.Context(), id, session.UserID)
	respondReservation(w, 200, map[string]string{"status": state}, err)
}

func (h Handler) inventoryQuoteLines(w http.ResponseWriter, r *http.Request) {
	h.orderQuoteLines(w, r, false)
}
func (h Handler) orderQuoteLines(w http.ResponseWriter, r *http.Request, membership bool) {
	session, id := h.ownedOrder(w, r, membership)
	if session == nil {
		return
	}
	lines, err := h.store.InventoryQuoteLines(r.Context(), id, session.UserID)
	respondReservation(w, 200, lines, err)
}

func (h Handler) ownedOrder(w http.ResponseWriter, r *http.Request, membership bool) (*models.Session, int) {
	session := h.session(w, r)
	if session == nil {
		return nil, 0
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return nil, 0
	}
	allowed, err := h.store.IsOwnedOrder(r.Context(), id, session.UserID, membership)
	if err != nil {
		respondReservation(w, 0, nil, err)
		return nil, 0
	}
	if !allowed {
		respondReservation(w, 0, nil, parallelbooking.ErrUnavailable)
		return nil, 0
	}
	return session, id
}
