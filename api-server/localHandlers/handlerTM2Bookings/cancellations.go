package handlerTM2Bookings

import (
	"net/http"
	"strconv"
	"strings"

	"api-server/v2/app/appCore"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2bookings"
	"github.com/gorilla/mux"
)

const exceptionResource = "tm2CancellationExceptions"

func RegisterCancellations(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2bookings.Store{DB: app.Db}}
	const booking = "/tm2/bookings/{id:[0-9]+}/participants"
	const participant = booking + "/{participant:[0-9]+}"
	helpers.CapabilityRoute(router, booking, resource, h.cancellationDetails).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, participant+"/cancel", resource, h.cancellation(false)).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/cancellation-exceptions", exceptionResource, h.cancellationCandidates).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, participant+"/exception", exceptionResource, h.cancellation(true)).Methods(http.MethodPost)
}

func (h handler) cancellationDetails(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	bookingID := helpers.RouteID(w, r)
	if bookingID == 0 {
		return
	}
	items, err := h.store.CancellationDetails(r.Context(), bookingID, session.UserID)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	if len(items) == 0 {
		helpers.WriteError(w, http.StatusNotFound, "not_found", "Booking participants are unavailable.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	helpers.WriteJSON(w, http.StatusOK, items)
}

func (h handler) cancellationCandidates(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	items, info, err := h.store.CancellationCandidates(r.Context(), session.UserID, page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	helpers.WriteResourcePage(w, items, info)
}

func (h handler) cancellation(exception bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
		if session == nil {
			return
		}
		bookingID := helpers.RouteID(w, r)
		if bookingID == 0 {
			return
		}
		participantID, err := strconv.Atoi(mux.Vars(r)["participant"])
		if err != nil || participantID <= 0 {
			helpers.WriteError(w, http.StatusBadRequest, "invalid_participant", "Invalid participant ID.")
			return
		}
		var input struct {
			Penalty *int64 `json:"expected_penalty_minor"`
			Agreed  *int64 `json:"agreed_penalty_minor,omitempty"`
			Reason  string `json:"reason,omitempty"`
		}
		if err := helpers.DecodeJSONBody(r, &input); err != nil || input.Penalty == nil || *input.Penalty < 0 ||
			exception != (input.Agreed != nil) {
			helpers.WriteError(w, http.StatusBadRequest, "invalid_cancellation", "Review the penalty and cancellation details.")
			return
		}
		input.Reason = strings.TrimSpace(input.Reason)
		if (exception && (*input.Agreed < 0 || *input.Agreed >= *input.Penalty || len(input.Reason) == 0 || len(input.Reason) > 1000)) ||
			(!exception && input.Reason != "") {
			helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_exception", "Enter the agreed penalty and a reason.")
			return
		}
		result, err := h.store.CancelParticipant(r.Context(), bookingID, participantID, session.UserID, *input.Penalty, input.Agreed, input.Reason)
		if err != nil {
			helpers.WriteDataError(w, err)
			return
		}
		switch result {
		case "cancelled":
			w.WriteHeader(http.StatusNoContent)
		case "missing":
			helpers.WriteError(w, http.StatusNotFound, "not_found", "Booking participant is unavailable.")
		case "penalty_changed":
			helpers.WriteError(w, http.StatusConflict, "penalty_changed", "The cancellation penalty changed. Refresh and review it before continuing.")
		case "exception_set":
			helpers.WriteError(w, http.StatusConflict, "exception_set", "An exception has already been recorded for this participant.")
		case "payment_unavailable":
			helpers.WriteError(w, http.StatusConflict, "payment_unavailable", "The original payment is unavailable for this refund.")
		default:
			helpers.WriteError(w, http.StatusConflict, "cancellation_unavailable", "The participant is unavailable for this cancellation.")
		}
	}
}
