package handlerTM2Events

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"

	"api-server/v2/modelMethods/tm2events"
)

// draftInput accepts RFC3339 instants and local date controls. Local values use
// the event's time zone, independently of the administrator's browser.
type draftInput struct {
	tm2events.Draft
	StartsAt             string          `json:"starts_at"`
	EndsAt               string          `json:"ends_at"`
	BookingOpensAt       json.RawMessage `json:"booking_opens_at"`
	BookingClosesAt      string          `json:"booking_closes_at"`
	CancellationCutoffAt string          `json:"cancellation_cutoff_at"`
}

func decodeDraft(raw json.RawMessage) (tm2events.Draft, error) {
	var input draftInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return input.Draft, err
	}
	draft := input.Draft
	draft.TimeZone = strings.TrimSpace(draft.TimeZone)
	if draft.TimeZone == "" || draft.TimeZone == "Local" {
		return draft, fmt.Errorf("invalid event time zone")
	}
	zone, err := time.LoadLocation(draft.TimeZone)
	if err != nil {
		return draft, err
	}
	// An explicit null selects publication. An omitted or empty date is invalid.
	if string(input.BookingOpensAt) != "null" {
		var opening string
		if err := json.Unmarshal(input.BookingOpensAt, &opening); err != nil {
			return draft, err
		}
		start, err := parseEventTime(opening, zone)
		if err != nil {
			return draft, err
		}
		draft.BookingOpensAt = &start
	}
	for _, field := range []struct {
		value string
		dest  *time.Time
	}{
		{input.StartsAt, &draft.StartsAt}, {input.EndsAt, &draft.EndsAt},
		{input.BookingClosesAt, &draft.BookingClosesAt},
		{input.CancellationCutoffAt, &draft.CancellationCutoffAt},
	} {
		result, err := parseEventTime(field.value, zone)
		if err != nil {
			return draft, err
		}
		*field.dest = result
	}
	return draft, nil
}

func parseEventTime(value string, zone *time.Location) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed, nil
	}
	const layout = "2006-01-02T15:04"
	parsed, err := time.ParseInLocation(layout, value, zone)
	if err != nil || parsed.Format(layout) != value {
		return time.Time{}, fmt.Errorf("invalid local event date")
	}
	// When clocks go back, two instants share that wall clock time. Require an
	// explicit RFC3339 offset to select which occurrence the caller means.
	_, offset := parsed.Zone()
	for _, nearby := range []time.Time{parsed.Add(-24 * time.Hour), parsed.Add(24 * time.Hour)} {
		_, other := nearby.Zone()
		if offset != other && parsed.Add(time.Duration(offset-other)*time.Second).In(zone).Format(layout) == value {
			return time.Time{}, fmt.Errorf("ambiguous local event date")
		}
	}
	return parsed, nil
}
