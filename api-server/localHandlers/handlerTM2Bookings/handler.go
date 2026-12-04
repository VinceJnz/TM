package handlerTM2Bookings

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"api-server/v2/app/appCore"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2bookings"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

const resource = "tm2Bookings"

type handler struct {
	app   *appCore.Config
	store tm2bookings.Store
}

func Register(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2bookings.Store{DB: app.Db}}
	helpers.CapabilityRoute(router, "/tm2/bookings", resource, h.list).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/bookings/direct", resource, h.createDirect).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/direct-offers", resource, h.directOffers).Methods(http.MethodGet)
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	items, info, err := h.store.List(r.Context(), session.UserID, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, items, info)
}

func (h handler) directOffers(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	date := r.URL.Query().Get("date")
	if date != "" {
		parsed, err := time.Parse(time.DateOnly, date)
		if err != nil || parsed.Year() < 1 {
			helpers.WriteError(w, http.StatusBadRequest, "invalid_date", "Select a valid start date.")
			return
		}
	}
	items, info, err := h.store.DirectOffers(r.Context(), session.UserID, date, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, items, info)
}

func (h handler) createDirect(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	var input tm2bookings.DirectDraft
	if err := helpers.DecodeJSONBody(r, &input); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid direct booking request.")
		return
	}
	start, startErr := time.Parse(time.DateOnly, input.StartDate)
	end, endErr := time.Parse(time.DateOnly, input.EndDate)
	if startErr != nil || endErr != nil || start.Year() < 1 || !end.After(start) ||
		input.VariantID <= 0 || input.Quantity <= 0 || input.PriceMinor == nil || *input.PriceMinor < 0 || input.Currency != "NZD" {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_direct_booking", "Check the product, quantity, dates, and price.")
		return
	}
	quote, err := h.store.CreateDirectDraft(r.Context(), session.UserID, input)
	var pg *pq.Error
	switch {
	case errors.Is(err, sql.ErrNoRows):
		helpers.WriteError(w, http.StatusConflict, "offer_unavailable", "Reload the offers for your dates before booking.")
	case errors.As(err, &pg) && pg.Constraint == "tm2_direct_booking_event_conflict":
		helpers.WriteError(w, http.StatusConflict, "reserved_for_event", "This product is reserved for an event during those dates.")
	case errors.As(err, &pg) && pg.Code == "22003":
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_direct_booking", "The quoted total is too large.")
	case err != nil:
		helpers.WriteDataError(w, err)
	default:
		helpers.WriteJSON(w, http.StatusCreated, quote)
	}
}
