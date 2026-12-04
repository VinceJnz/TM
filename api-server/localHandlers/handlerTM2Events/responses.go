package handlerTM2Events

import (
	"errors"
	"net/http"
	"strconv"

	"api-server/v2/app/appCore"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2events"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

const responseResource = "tm2EventResponses"

func RegisterResponses(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2events.Store{DB: app.Db}}
	helpers.CapabilityRoute(router, "/tm2/event-responses", responseResource, h.listResponseEvents).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/event-responses/{id:[0-9]+}", responseResource, h.eventResponses).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/event-responses/{id:[0-9]+}/dispute", responseResource, h.setResponseHold).Methods(http.MethodPut)
}

func (h handler) listResponseEvents(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	items, info, err := h.store.ResponseEvents(r.Context(), session.UserID, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, items, info)
}

func (h handler) eventResponses(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var after int64
	if raw := r.URL.Query().Get("after"); raw != "" {
		var err error
		after, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || after < 0 {
			helpers.WriteError(w, http.StatusBadRequest, "invalid_cursor", "Invalid response cursor.")
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	const limit = 25
	items, err := h.store.Responses(r.Context(), id, session.UserID, after, limit)
	var pg *pq.Error
	switch {
	case errors.As(err, &pg) && pg.Code == "42501":
		helpers.WriteError(w, http.StatusNotFound, "responses_unavailable", "Event responses are unavailable.")
	case err != nil:
		helpers.WriteDataError(w, err)
	default:
		var next int64
		if len(items) == limit {
			next = items[len(items)-1].ParticipantID
		}
		helpers.WriteJSON(w, http.StatusOK, struct {
			Items []tm2events.ParticipantResponse `json:"items"`
			Next  int64                           `json:"next,omitempty"`
		}{Items: items, Next: next})
	}
}

func (h handler) setResponseHold(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		Open *bool `json:"open"`
	}
	if err := helpers.DecodeJSONBody(r, &input); err != nil || input.Open == nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_dispute", "Choose whether the dispute is open.")
		return
	}
	ok, err := h.store.SetResponseHold(r.Context(), id, session.UserID, *input.Open)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	if !ok {
		helpers.WriteError(w, http.StatusNotFound, "responses_unavailable", "Dispute controls are unavailable.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
