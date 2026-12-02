package handlerParallelBooking

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
)

func decodeTripDetails(w http.ResponseWriter, r *http.Request, input any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<10))
	decoder.DisallowUnknownFields()
	return decoder.Decode(input) == nil && decoder.Decode(new(any)) == io.EOF
}

func validTripDetails(input *parallelbooking.TripDetails) bool {
	input.Title = strings.TrimSpace(input.Title)
	if input.EndDate == "" {
		input.EndDate = input.Date
	}
	start, startErr := time.Parse("2006-01-02", input.Date)
	end, endErr := time.Parse("2006-01-02", input.EndDate)
	return input.Title != "" && len([]rune(input.Title)) <= 200 && !strings.ContainsRune(input.Title, 0) &&
		len([]rune(input.Requirements)) <= 4000 && !strings.ContainsRune(input.Requirements, 0) &&
		startErr == nil && endErr == nil && start.Year() >= 1 && !end.Before(start) &&
		(!(input.PaidEntry || input.LeaderApproval) || end.Sub(start) < 366*24*time.Hour) &&
		(input.Capacity == nil || (*input.Capacity >= 1 && *input.Capacity <= 10000)) &&
		(!input.RequireAcknowledgement || strings.TrimSpace(input.Requirements) != "") &&
		(input.InitialPrice == nil || (input.PaidEntry && *input.InitialPrice >= 0 && *input.InitialPrice <= 99999999))
}

func (h Handler) organiserTrips(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trips, err := h.store.OrganiserTrips(r.Context(), session.UserID, session.AccessScope == "any")
	respond(w, 200, trips, err)
}

func (h Handler) editTrip(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		parallelbooking.TripDetails
		Version int `json:"version"`
	}
	if !decodeTripDetails(w, r, &input) || !validTripDetails(&input.TripDetails) {
		helpers.WriteError(w, 400, "invalid_trip", "Enter valid trip details and an initial price if required")
		return
	}
	err := h.store.EditTrip(r.Context(), id, session.UserID, input.Version, session.AccessScope == "any", input.TripDetails)
	respondTripChange(w, 204, nil, err)
}

func (h Handler) tripPublication(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		Version   int   `json:"version"`
		Published *bool `json:"published"`
	}
	if !decodeMembership(w, r, &input) || input.Published == nil {
		helpers.WriteError(w, 400, "invalid_publication", "Choose whether to publish the trip")
		return
	}
	err := h.store.SetTripPublication(r.Context(), id, session.UserID, input.Version, session.AccessScope == "any", *input.Published)
	respondTripChange(w, 204, nil, err)
}

func respondTripChange(w http.ResponseWriter, status int, result any, err error) {
	switch {
	case errors.Is(err, parallelbooking.ErrStaleTrip):
		helpers.WriteError(w, 409, "stale_record", "This trip changed. Reload the trip before saving.")
	case errors.Is(err, parallelbooking.ErrTripDates):
		helpers.WriteError(w, 409, "trip_has_bookings", "Active bookings or lodge allocations prevent changing the dates.")
	case errors.Is(err, parallelbooking.ErrTripRules):
		helpers.WriteError(w, 409, "trip_has_bookings", "Existing bookings prevent changing the booking or acknowledgement rules.")
	case errors.Is(err, parallelbooking.ErrTripFull):
		helpers.WriteError(w, 409, "trip_full", "The limit cannot be lower than the number of held or booked places.")
	case errors.Is(err, parallelbooking.ErrTripEntryRate):
		helpers.WriteError(w, 409, "entry_price_required", "Add an entry option with a price before publishing the trip.")
	case errors.Is(err, parallelbooking.ErrTripPast):
		helpers.WriteError(w, 409, "trip_in_past", "Choose a start date today or later.")
	default:
		respond(w, status, result, err)
	}
}
