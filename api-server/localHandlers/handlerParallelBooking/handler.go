package handlerParallelBooking

import (
	"api-server/v2/app/appCore"
	"api-server/v2/internal/bookingschema"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"api-server/v2/models"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gorilla/mux"
)

type Handler struct {
	store parallelbooking.Store
	key   appCore.ContextKey
	app   *appCore.Config
}

func Register(app *appCore.Config, router *mux.Router, schema string) {
	h := Handler{store: parallelbooking.Store{DB: app.Db, Schema: bookingschema.Name(schema)}, key: app.SessionIDKey, app: app}
	const base = "/booking-v2"
	const member = "bookingV2"
	const organiser = "bookingV2Organiser"
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}/allocations/{allocation:[0-9]+}", "bookingV2Inventory", h.releaseAllocation).Methods(http.MethodDelete)
	helpers.CapabilityRoute(router, base+"/inventory/pricing-options", "bookingV2Inventory", h.pricingOptions).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/inventory/categories", "bookingV2Inventory", h.inventoryCategories).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}", "bookingV2Inventory", h.editInventory).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/finance", "bookingV2Finance", h.inventoryPayments).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/finance/open-checkouts", "bookingV2Finance", h.openCheckouts).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/finance/open-checkouts/{id:[0-9]+}", "bookingV2Finance", h.reconcileOpenCheckout).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/finance/{id:[0-9]+}/refunds", "bookingV2Finance", h.inventoryRefund).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/vouchers", "bookingV2Vouchers", h.inventoryVouchers).Methods(http.MethodGet, http.MethodPost)
	h.registerReservations(router, base+"/reservations")
	h.registerMembership(router, base+"/membership", base+"/membership-admin")
	h.registerTripEntry(router, base)
	h.registerTripInventory(router, base)
	h.registerPricing(router, base)
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}/variants", "bookingV2Inventory", h.variants).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}/variants/{variant:[0-9]+}", "bookingV2Inventory", h.changeVariant).Methods(http.MethodPost, http.MethodDelete)
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}/variants/{variant:[0-9]+}/prices", "bookingV2Inventory", h.prices).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}/variants/{variant:[0-9]+}/prices/{date:[0-9-]+}", "bookingV2Inventory", h.changeInventoryDraft).Methods(http.MethodPost, http.MethodDelete)
	helpers.CapabilityRoute(router, base+"/inventory/{id:[0-9]+}/allocations", "bookingV2Inventory", h.lodgeAllocations).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/inventory", "bookingV2Inventory", h.inventory).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/trips", member, h.list).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/trips/{id:[0-9]+}/attendance", member, h.attend).Methods(http.MethodPost, http.MethodDelete)
	helpers.CapabilityRoute(router, base+"/trips/{id:[0-9]+}/people", member, h.people).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/organiser", organiser, h.organiserTrips).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/organiser", organiser, h.create).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/details", organiser, h.editTrip).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/publication", organiser, h.tripPublication).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/roster", organiser, h.roster).Methods(http.MethodGet)
}

func (h Handler) session(w http.ResponseWriter, r *http.Request) *models.Session {
	session := helpers.RequiredSession(w, r, h.key)
	if session != nil && session.AccessScope != "own" && session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Booking access required")
		return nil
	}
	return session
}

func respond(w http.ResponseWriter, status int, result any, err error) {
	if errors.Is(err, parallelbooking.ErrUnavailable) {
		helpers.WriteError(w, 404, "unavailable", "Trip unavailable")
	} else if errors.Is(err, parallelbooking.ErrTripFull) {
		helpers.WriteError(w, 409, "trip_full", "There are insufficient places on this trip")
	} else if errors.Is(err, parallelbooking.ErrAcknowledgement) {
		helpers.WriteError(w, 400, "acknowledgement_required", "Confirm the trip requirements for your participants")
	} else if errors.Is(err, parallelbooking.ErrParticipants) {
		helpers.WriteError(w, 409, "participants_unavailable", "One or more participants are unavailable or already booked")
	} else if err != nil {
		log.Printf("parallel booking operation failed: %v", err)
		helpers.WriteError(w, 500, "internal_error", "Booking operation failed")
	} else if status == http.StatusNoContent {
		w.WriteHeader(status)
	} else {
		helpers.WriteJSON(w, status, result)
	}
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trips, err := h.store.List(r.Context(), session.UserID)
	respond(w, 200, trips, err)
}

func (h Handler) create(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Trip administration required")
		return
	}
	var input struct {
		parallelbooking.TripDetails
		Published *bool `json:"published"`
	}
	if !decodeTripDetails(w, r, &input) || !validTripDetails(&input.TripDetails) {
		helpers.WriteError(w, 400, "invalid_trip", "Enter a title, valid trip dates, and requirements within the form limits")
		return
	}
	published := input.Published == nil || *input.Published
	if input.Published != nil && published && input.PaidEntry && input.InitialPrice == nil {
		respondTripChange(w, 201, nil, parallelbooking.ErrTripEntryRate)
		return
	}
	id, err := h.store.CreateTrip(r.Context(), session.UserID, input.TripDetails, published)
	respondTripChange(w, 201, map[string]int{"id": id}, err)
}

func (h Handler) attend(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	if r.Method == http.MethodDelete {
		respond(w, 204, nil, h.store.Cancel(r.Context(), id, session.UserID))
		return
	}
	var input struct {
		People       []int `json:"participant_ids"`
		Acknowledged bool  `json:"requirements_acknowledged"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != io.EOF {
		if err != nil || (input.People != nil && len(input.People) == 0) || len(input.People) > 25 || decoder.Decode(new(any)) != io.EOF {
			helpers.WriteError(w, 400, "invalid_participants", "Choose between one and 25 participants")
			return
		}
		seen := map[int]bool{}
		for _, person := range input.People {
			if person <= 0 || seen[person] {
				helpers.WriteError(w, 400, "invalid_participants", "Choose distinct participants")
				return
			}
			seen[person] = true
		}
	}
	respond(w, 204, nil, h.store.Confirm(r.Context(), id, session.UserID, input.Acknowledged, input.People...))
}

func (h Handler) roster(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	names, err := h.store.Roster(r.Context(), id, session.UserID, session.AccessScope == "any")
	respond(w, 200, names, err)
}

func (h Handler) people(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trip := helpers.RouteID(w, r)
	if trip == 0 {
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(search)) < 2 || len([]rune(search)) > 100 || strings.ContainsRune(search, 0) {
		helpers.WriteError(w, 400, "invalid_search", "Enter two to 100 characters")
		return
	}
	people, err := h.store.SearchPeople(r.Context(), trip, session.UserID, search)
	respond(w, 200, people, err)
}
