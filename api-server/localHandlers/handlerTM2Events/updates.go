package handlerTM2Events

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2events"
)

func (h handler) leading(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	items, info, err := h.store.Leading(r.Context(), user.UserID, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	helpers.WriteResourcePage(w, items, info)
}
func (h handler) updates(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	items, info, err := h.store.Updates(r.Context(), user.UserID, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	helpers.WriteResourcePage(w, items, info)
}
func (h handler) respond(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input tm2events.Reply
	if helpers.DecodeJSONBody(r, &input) != nil {
		helpers.WriteError(w, 400, "invalid_request", "Invalid response.")
		return
	}
	input.Details = strings.TrimSpace(input.Details)
	valid := false
	switch input.Action {
	case "notify":
		valid = input.Details != "" && utf8.RuneCountInString(input.Details) <= 4000 && !strings.ContainsRune(input.Details, 0)
	case "accept", "withdraw":
		valid = input.UpdateID > 0
	}
	if !valid {
		helpers.WriteError(w, 422, "invalid_response", "Check the change details or response.")
		return
	}
	result, err := h.store.Respond(r.Context(), user.UserID, id, input)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	switch result {
	case "ok":
		w.WriteHeader(204)
	case "stale":
		helpers.WriteError(w, 409, "stale_record", "Reload trip updates.")
	default:
		helpers.WriteError(w, 404, "not_found", "Trip update unavailable.")
	}
}
