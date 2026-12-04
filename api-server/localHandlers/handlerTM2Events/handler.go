package handlerTM2Events

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"api-server/v2/app/appCore"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2events"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

const resource = "tm2Events"

type handler struct {
	app   *appCore.Config
	store tm2events.Store
}

func Register(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2events.Store{DB: app.Db}}
	helpers.CapabilityRoute(router, "/tm2/events/admin", resource, h.list).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/events/admin", resource, h.create).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/events/admin/choices", resource, h.choices).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/events/admin/{id:[0-9]+}/products", resource, h.products).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/events/admin/{id:[0-9]+}/products", resource, h.reserveProduct).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/events/admin/{id:[0-9]+}/publish", resource, h.publish).Methods(http.MethodPost)
}

func (h handler) choices(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	choices, err := h.store.Choices(r.Context())
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, choices)
}

func (h handler) products(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	items, err := h.store.Products(r.Context(), id)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, items)
}

func (h handler) publish(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		Revision int64 `json:"questionnaire_revision_id"`
		Version  int64 `json:"version"`
	}
	if err := helpers.DecodeJSONBody(r, &input); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid event publication request.")
		return
	}
	if input.Version <= 0 {
		helpers.WriteError(w, http.StatusConflict, "stale_record", "Reload the event before publishing.")
		return
	}
	if input.Revision <= 0 {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event_publication", "Select a published questionnaire revision.")
		return
	}
	status, err := h.store.Publish(r.Context(), id, input.Revision, input.Version)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	switch status {
	case "published":
		w.WriteHeader(http.StatusNoContent)
	case "missing":
		helpers.WriteError(w, http.StatusNotFound, "not_found", "Event not found.")
	case "stale":
		helpers.WriteError(w, http.StatusConflict, "stale_record", "Reload the event before publishing.")
	case "invalid":
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event_publication",
			"Publication requires an eligible leader, a booking window that has not ended, a reserved product, and an active questionnaire.")
	default:
		helpers.WriteError(w, http.StatusInternalServerError, "internal_error", "Could not publish the event.")
	}
}

func (h handler) authorize(w http.ResponseWriter, r *http.Request) bool {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return false
	}
	if !strings.EqualFold(session.AccessScope, "any") {
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "Event administration requires any scope.")
		return false
	}
	return true
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	events, info, err := h.store.List(r.Context(), page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, events, info)
}

func (h handler) create(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	var raw json.RawMessage
	if err := helpers.DecodeJSONBody(r, &raw); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid event draft request.")
		return
	}
	draft, err := decodeDraft(raw)
	if err != nil {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event_time", "Use valid event dates and an IANA time zone. Use an explicit offset for ambiguous local dates.")
		return
	}
	draft.Name = strings.TrimSpace(draft.Name)
	draft.TimeZone = strings.TrimSpace(draft.TimeZone)
	if draft.ResponseRetentionMonths == 0 {
		draft.ResponseRetentionMonths = 6
	}
	if draft.Name == "" || len(draft.Name) > 255 || draft.TimeZone == "" || len(draft.TimeZone) > 255 ||
		draft.LeaderID <= 0 || draft.CommitteeID <= 0 || draft.StartsAt.IsZero() ||
		!draft.EndsAt.After(draft.StartsAt) || draft.BookingOpensAt.IsZero() ||
		!draft.BookingClosesAt.After(draft.BookingOpensAt) || draft.BookingClosesAt.After(draft.StartsAt) ||
		draft.CancellationCutoffAt.IsZero() || draft.CancellationCutoffAt.After(draft.StartsAt) ||
		draft.CancellationPenaltyBPS < 0 || draft.CancellationPenaltyBPS > 10000 || draft.ResponseRetentionMonths < 1 {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event", "Check the event dates, name, leader, committee and policy settings.")
		return
	}
	id, err := h.store.CreateDraft(r.Context(), draft)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	if !id.Valid {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event_assignment",
			"Choose a valid time zone, an active leader with membership on the event start date, and a committee group.")
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, map[string]int64{"id": id.Int64})
}

func (h handler) reserveProduct(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	eventID := helpers.RouteID(w, r)
	if eventID == 0 {
		return
	}
	input := struct {
		ProductID int64   `json:"product_id"`
		Variants  []int64 `json:"variant_ids"`
		Required  bool    `json:"required_per_participant"`
	}{Required: true}
	if err := helpers.DecodeJSONBody(r, &input); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid event product request.")
		return
	}
	if input.ProductID <= 0 || len(input.Variants) == 0 {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event_product", "Select a product and at least one variant.")
		return
	}
	days, err := h.store.ReserveProduct(r.Context(), eventID, input.ProductID, input.Variants, input.Required)
	var pg *pq.Error
	if errors.As(err, &pg) && (pg.Code == "23P01" || pg.Code == "23505") {
		helpers.WriteError(w, http.StatusConflict, "event_product_conflict", "This product is already assigned or a booking overlaps the reservation dates.")
		return
	}
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	if days == 0 {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_event_product", "Check the event dates and select active variants of a published dated product.")
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, map[string]int{"reserved_dates": days})
}
