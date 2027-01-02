package handlerTM2Events

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"

	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2events"
)

func validPenalty(value *int) bool {
	return value == nil || (*value >= 0 && *value <= 10000)
}

func validatePlan(raw json.RawMessage) (tm2events.Draft, string) {
	d, err := decodeDraft(raw)
	if err != nil {
		return d, "invalid_event_time"
	}
	d.Name = strings.TrimSpace(d.Name)
	d.Location = strings.TrimSpace(d.Location)
	if d.ResponseRetentionMonths == 0 {
		d.ResponseRetentionMonths = 6
	}
	positive := func(n *int) bool { return n == nil || (*n > 0 && *n <= math.MaxInt32) }
	if d.Name == "" || len(d.Name) > 255 || len(d.Location) > 255 || !positive(d.TripType) || len(d.Description) > 32768 || strings.ContainsRune(d.Name+d.Description+d.Location, 0) ||
		len(d.TimeZone) > 255 || d.CommitteeID <= 0 || d.CommitteeID > math.MaxInt32 ||
		!positive(d.LeaderID) || !positive(d.PlanningID) || !positive(d.Capacity) ||
		(d.LeaderID == nil && d.PlanningID == nil) || !validPenalty(d.CancellationPenaltyBPS) ||
		d.ResponseRetentionMonths < 1 || d.ResponseRetentionMonths > math.MaxInt32 {
		return d, "invalid_event"
	}
	if d.StartsAt.Year() < 1 || d.EndsAt.Year() < 1 || d.BookingClosesAt.Year() < 1 || d.CancellationCutoffAt.Year() < 1 ||
		!d.EndsAt.After(d.StartsAt) || (d.BookingOpensAt != nil && (d.BookingOpensAt.Year() < 1 || !d.BookingClosesAt.After(*d.BookingOpensAt))) || d.BookingClosesAt.After(d.StartsAt) || d.CancellationCutoffAt.After(d.StartsAt) {
		return d, "invalid_event_time"
	}
	return d, ""
}

func (h handler) change(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.authorize(w, r) {
			return
		}
		var id int
		if action != "create" {
			id = helpers.RouteID(w, r)
			if id == 0 {
				return
			}
		}
		var raw json.RawMessage
		var input struct {
			Version int64 `json:"version"`
		}
		if helpers.DecodeJSONBody(r, &raw) != nil || json.Unmarshal(raw, &input) != nil {
			helpers.WriteError(w, 400, "invalid_request", "Invalid trip request.")
			return
		}
		if id != 0 && input.Version <= 0 {
			helpers.WriteError(w, 409, "stale_record", "Reload the trip before changing it.")
			return
		}
		var draft tm2events.Draft
		if action == "create" || action == "edit" {
			var issue string
			draft, issue = validatePlan(raw)
			if issue != "" {
				helpers.WriteError(w, 422, issue, "Check the trip dates, contact, committee and policy settings.")
				return
			}
		}
		out, err := h.store.Plan(r.Context(), action, id, input.Version, draft)
		if err != nil {
			helpers.WriteDataError(w, err)
			return
		}
		switch out.Status {
		case "created":
			helpers.WriteJSON(w, http.StatusCreated, map[string]int64{"id": out.ID})
		case "cancelled", "updated":
			w.WriteHeader(http.StatusNoContent)
		case "missing":
			helpers.WriteError(w, 404, "not_found", "Trip unavailable.")
		case "stale":
			helpers.WriteError(w, 409, "stale_record", "Reload the trip before changing it.")
		case "booked", "closed", "duplicate", "overlap", "stock":
			helpers.WriteError(w, 409, "event_"+out.Status, "The change conflicts with the trip, leader or reservations.")
		case "details":
			helpers.WriteError(w, 422, "missing_trip_details", "Set the location and trip type first.")
		case "leader", "assignment":
			helpers.WriteError(w, 422, "invalid_event_assignment", "Check the time zone, committee and leader eligibility on the start date.")
		default:
			helpers.WriteError(w, 500, "internal_error", "Could not save the trip.")
		}
	}
}

// Batches share the single-draft checks. Preview is read-only and commit
// rechecks every submitted row, including concurrent calendar changes.
func (h handler) batch(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	var input struct {
		Rows   []json.RawMessage `json:"rows"`
		Commit bool              `json:"commit"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || len(input.Rows) < 1 || len(input.Rows) > 100 {
		helpers.WriteError(w, 400, "invalid_batch", "Submit one to 100 trips, up to 2 MiB.")
		return
	}
	results := make([]tm2events.PlanResult, len(input.Rows))
	var ready []tm2events.Draft
	for i, raw := range input.Rows {
		d, issue := validatePlan(raw)
		if len(raw) > 64<<10 {
			issue = "invalid_event"
		}
		if issue != "" {
			results[i].Status = issue
			continue
		}
		for _, prior := range ready {
			if strings.EqualFold(prior.Name, d.Name) && prior.StartsAt.Equal(d.StartsAt) {
				issue = "duplicate"
				break
			}
			if d.LeaderID != nil && prior.LeaderID != nil && *d.LeaderID == *prior.LeaderID && prior.StartsAt.Before(d.EndsAt) && d.StartsAt.Before(prior.EndsAt) {
				issue = "overlap"
				break
			}
		}
		if issue != "" {
			results[i].Status = issue
			continue
		}
		action := "preview"
		if input.Commit {
			action = "create"
		}
		result, err := h.store.Plan(r.Context(), action, 0, 0, d)
		if err != nil {
			helpers.WriteDataError(w, err)
			return
		}
		results[i] = result
		if result.Status == "ready" || result.Status == "created" {
			ready = append(ready, d)
		}
	}
	helpers.WriteJSON(w, http.StatusOK, results)
}
