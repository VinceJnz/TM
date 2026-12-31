package handlerTM2Cycles

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"api-server/v2/localHandlers/helpers"
	"github.com/gorilla/mux"
)

func (h handler) registerApplications(router *mux.Router) {
	const own = "tm2MembershipOffers"
	const review = "tm2MembershipApprovals"
	const policy = "tm2MembershipPolicy"
	helpers.CapabilityRoute(router, "/tm2/membership-summary", own, h.summary).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/membership-history", own, h.history).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/membership-applications", own, h.applications(false)).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/membership-applications", own, h.apply).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/membership-approvals", review, h.applications(true)).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/membership-approvals/{id:[0-9]+}", review, h.decide).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/membership-policy", policy, h.policy).Methods(http.MethodGet, http.MethodPut)
}

func (h handler) summary(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil {
		return
	}
	day := r.URL.Query().Get("on")
	if day != "" {
		if parsed, err := time.Parse(time.DateOnly, day); err != nil || parsed.Year() < 1 {
			helpers.WriteError(w, 422, "invalid_dates", "Use a valid service date.")
			return
		}
	}
	out, err := h.store.Summary(r.Context(), user.UserID, day)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	helpers.WriteJSON(w, http.StatusOK, out)
}

func (h handler) history(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	items, info, err := h.store.History(r.Context(), user.UserID, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	helpers.WriteResourcePage(w, items, info)
}

func (h handler) applications(admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
		if user == nil {
			return
		}
		owner := &user.UserID
		if admin {
			if !anyScope(w, user.AccessScope) {
				return
			}
			owner = nil
		}
		page, ok := helpers.ReadResourcePage(w, r)
		if !ok {
			return
		}
		items, info, err := h.store.Applications(r.Context(), owner, page)
		if err != nil {
			helpers.WriteDataError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		helpers.WriteResourcePage(w, items, info)
	}
}

func (h handler) apply(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil {
		return
	}
	var input struct {
		Cycle int64 `json:"cycle_id"`
	}
	if helpers.DecodeJSONBody(r, &input) != nil || input.Cycle <= 0 {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Select a membership cycle.")
		return
	}
	id, err := h.store.Apply(r.Context(), user.UserID, input.Cycle)
	if errors.Is(err, sql.ErrNoRows) {
		helpers.WriteError(w, http.StatusConflict, "offer_unavailable", "Refresh your applications and membership offers.")
		return
	}
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func anyScope(w http.ResponseWriter, scope string) bool {
	if strings.EqualFold(scope, "any") {
		return true
	}
	helpers.WriteError(w, http.StatusForbidden, "forbidden", "Membership administration requires any scope.")
	return false
}

func saveResponse(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		helpers.WriteError(w, http.StatusConflict, "stale_record", "Reload the record before trying again.")
	} else if err != nil {
		helpers.WriteDataError(w, err)
	} else {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h handler) decide(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil || !anyScope(w, user.AccessScope) {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		Version int64  `json:"version"`
		Status  string `json:"status"`
		Reason  string `json:"reason"`
	}
	if helpers.DecodeJSONBody(r, &input) != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid decision.")
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if (input.Status != "approved" && input.Status != "declined") || (input.Status == "declined" && input.Reason == "") ||
		utf8.RuneCountInString(input.Reason) > 500 || strings.ContainsRune(input.Reason, 0) {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_decision", "Choose a decision and explain a decline.")
		return
	}
	saveResponse(w, h.store.Decide(r.Context(), id, user.UserID, input.Version, input.Status, input.Reason))
}

func (h handler) policy(w http.ResponseWriter, r *http.Request) {
	user := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if user == nil || !anyScope(w, user.AccessScope) {
		return
	}
	if r.Method == http.MethodGet {
		out, err := h.store.Policy(r.Context())
		if err != nil {
			helpers.WriteDataError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		helpers.WriteJSON(w, http.StatusOK, out)
		return
	}
	var input struct {
		Version int64 `json:"version"`
		Same    *bool `json:"same_checkout"`
	}
	if helpers.DecodeJSONBody(r, &input) != nil || input.Same == nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Select a pricing option.")
		return
	}
	saveResponse(w, h.store.UpdatePolicy(r.Context(), user.UserID, input.Version, *input.Same))
}
