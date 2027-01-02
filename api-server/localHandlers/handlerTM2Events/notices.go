package handlerTM2Events

import (
	"api-server/v2/localHandlers/helpers"
	"net/http"
)

func (h handler) notices(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	rows, info, err := h.store.Notices(r.Context(), user.UserID, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	helpers.WriteResourcePage(w, rows, info)
}
func (h handler) volunteers(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	rows, info, err := h.store.Volunteers(r.Context(), id, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	helpers.WriteResourcePage(w, rows, info)
}
func (h handler) volunteer(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		Interested *bool `json:"interested"`
	}
	if helpers.DecodeJSONBody(r, &input) != nil || input.Interested == nil {
		helpers.WriteError(w, 400, "invalid_request", "Choose a volunteer option.")
		return
	}
	changed, err := h.store.Volunteer(r.Context(), id, user.UserID, *input.Interested)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	if !changed {
		helpers.WriteError(w, 409, "volunteer_unavailable", "Check your membership and refresh the schedule.")
		return
	}
	w.WriteHeader(204)
}
