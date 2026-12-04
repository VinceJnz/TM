package handlerTM2Bookings

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"api-server/v2/app/appCore"
	"api-server/v2/app/services/tm2eventbookings"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2bookings"
	"api-server/v2/models"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

func RegisterEvents(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2bookings.Store{DB: app.Db}}
	helpers.CapabilityRoute(router, "/tm2/events", resource, h.events).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/events/{id:[0-9]+}/booking-form", resource, h.eventForm).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/events/{id:[0-9]+}/participant-offers", resource, h.participantOffers).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/events/{id:[0-9]+}/bookings", resource, h.createEventBooking).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/booking-participants", resource, h.findParticipants).Methods(http.MethodGet)
}

func (h handler) events(w http.ResponseWriter, r *http.Request) {
	if helpers.RequiredSession(w, r, h.app.SessionIDKey) == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	items, info, err := h.store.Events(r.Context(), page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, items, info)
}

func (h handler) eventForm(w http.ResponseWriter, r *http.Request) {
	if helpers.RequiredSession(w, r, h.app.SessionIDKey) == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	form, err := h.store.EventForm(r.Context(), id)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, form)
}

func (h handler) participantOffers(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var person tm2bookings.EventPerson
	if err := helpers.DecodeJSONBody(r, &person); err != nil || !tm2eventbookings.ValidPerson(person) {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_participant", "Select an account or enter the guest's birth date.")
		return
	}
	offers, err := h.store.EventOffers(r.Context(), id, session.UserID, person)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, offers)
}

func (h handler) findParticipants(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(search) > 120 {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_search", "Enter a shorter search term.")
		return
	}
	items, err := h.store.SearchParticipants(r.Context(), session.UserID, search)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, items)
}

func (h handler) createEventBooking(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var draft tm2bookings.EventDraft
	if err := helpers.DecodeJSONBody(r, &draft); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid event booking request.")
		return
	}
	quote, err := (tm2eventbookings.Service{Store: h.store}).Create(r.Context(), id, session.UserID, draft)
	var pg *pq.Error
	switch {
	case errors.Is(err, models.ErrStaleRecord), errors.Is(err, sql.ErrNoRows):
		helpers.WriteError(w, http.StatusConflict, "event_unavailable", "Reload the event before saving a booking.")
	case errors.Is(err, models.ErrQuestionnaire):
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_answers", "Complete the required questionnaire answers for every participant.")
	case errors.Is(err, tm2eventbookings.ErrInvalidParticipant):
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_participant", "Check the participants, dates, and product choices.")
	case errors.As(err, &pg) && (strings.HasPrefix(pg.Constraint, "tm2_event_") || pg.Code == "23505"):
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event_variant", "Select eligible variants for all required products and check the participant dates.")
	case errors.As(err, &pg) && pg.Code == "22003":
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event_quote", "The quoted total is too large.")
	case err != nil:
		helpers.WriteDataError(w, err)
	default:
		helpers.WriteJSON(w, http.StatusCreated, quote)
	}
}
