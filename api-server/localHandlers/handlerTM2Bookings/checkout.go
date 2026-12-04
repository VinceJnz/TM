package handlerTM2Bookings

import (
	"errors"
	"net/http"

	"api-server/v2/app/appCore"
	"api-server/v2/app/services/tm2checkout"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2bookings"
	"github.com/gorilla/mux"
)

func RegisterPayments(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2bookings.Store{DB: app.Db}}
	helpers.CapabilityRoute(router, "/tm2/bookings/{id:[0-9]+}/checkout", resource, h.checkout).Methods(http.MethodPost)
}

func (h handler) checkout(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		Amount   *int64 `json:"amount_minor"`
		Currency string `json:"currency"`
	}
	if err := helpers.DecodeJSONBody(r, &input); err != nil || input.Amount == nil ||
		*input.Amount < 0 || input.Currency != "NZD" {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_quote", "Review the booking total before continuing.")
		return
	}
	service := tm2checkout.Service{Store: h.store}
	if h.app.PaymentSvc != nil && h.app.PaymentSvc.Client != nil {
		service.Provider = h.app.PaymentSvc
	}
	result, err := service.Start(r.Context(), session.UserID, id, *input.Amount, input.Currency)
	if errors.Is(err, tm2checkout.ErrPaymentUnavailable) {
		helpers.WriteError(w, http.StatusServiceUnavailable, "payment_unavailable", "Payment could not be started. Please retry.")
		return
	}
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	switch result.State {
	case "checkout", "confirmed":
		helpers.WriteJSON(w, http.StatusOK, result)
	case "missing":
		helpers.WriteError(w, http.StatusNotFound, "not_found", "Booking not found.")
	case "quote_changed":
		helpers.WriteError(w, http.StatusConflict, "quote_changed", "The quote or its eligibility changed. Refresh the booking and review the new price.")
	case "capacity", "reserved":
		helpers.WriteError(w, http.StatusConflict, "stock_unavailable", "The requested stock is no longer available.")
	case "incomplete", "empty":
		helpers.WriteError(w, http.StatusUnprocessableEntity, "incomplete_booking", "Complete the booking details before continuing.")
	default:
		helpers.WriteError(w, http.StatusConflict, "checkout_unavailable", "The booking is not available for checkout.")
	}
}
