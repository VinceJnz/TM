package handlerTM2Events

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2events"
)

func (h handler) saveBookingPolicy(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	actor := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	var input struct {
		Version int64           `json:"version"`
		Open    json.RawMessage `json:"open_days"`
		Close   *int            `json:"close_days"`
		Cutoff  *int            `json:"cutoff_days"`
		Penalty *int            `json:"cancellation_penalty_bps"`
	}
	if helpers.DecodeJSONBody(r, &input) != nil {
		helpers.WriteError(w, 400, "invalid_request", "Check the policy fields.")
		return
	}
	stale := func() { helpers.WriteError(w, 409, "stale_record", "Reload the current booking policy.") }
	if input.Version < 1 {
		stale()
		return
	}
	var open *int
	if json.Unmarshal(input.Open, &open) != nil || input.Close == nil || input.Cutoff == nil ||
		*input.Close < 0 || *input.Close > 3660 || *input.Cutoff < 0 || *input.Cutoff > 3660 ||
		(open != nil && (*open <= *input.Close || *open > 3660)) {
		helpers.WriteError(w, 422, "invalid_policy", "Check the day counts and make sure bookings open before they close.")
		return
	}
	if !validPenalty(input.Penalty) {
		helpers.WriteError(w, 422, "invalid_policy", "The late cancellation penalty must be between 0 and 100 percent.")
		return
	}
	policy := tm2events.BookingPolicy{OpenDays: open, CloseDays: *input.Close, CutoffDays: *input.Cutoff, PenaltyBPS: input.Penalty, Version: input.Version}
	err := h.store.UpdateBookingPolicy(r.Context(), actor.UserID, policy)
	if errors.Is(err, sql.ErrNoRows) {
		stale()
		return
	}
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
