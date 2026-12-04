package handlerTM2Cycles

import (
	"net/http"
	"strings"
	"time"

	"api-server/v2/app/appCore"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/gorilla/mux"
)

const manualResource = "tm2ManualMembershipPayments"

func RegisterManualPayments(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2cycles.Store{DB: app.Db}}
	helpers.CapabilityRoute(router, "/tm2/my-manual-membership-payments", "tm2MembershipOffers", h.manualPayments(false)).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/manual-membership-payments", manualResource, h.manualPayments(true)).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/manual-membership-payments/{id:[0-9]+}", manualResource, h.recordManualPayment).Methods(http.MethodPost)
}

func (h handler) manualPayments(administration bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
		if session == nil {
			return
		}
		var owner *int
		if administration {
			if !authorizeManualPayments(w, session.AccessScope) {
				return
			}
		} else {
			owner = &session.UserID
		}
		page, ok := helpers.ReadResourcePage(w, r)
		if !ok {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		payments, info, err := h.store.ManualPayments(r.Context(), owner, page)
		if err != nil {
			helpers.WriteDataError(w, err)
			return
		}
		helpers.WriteResourcePage(w, payments, info)
	}
}

func authorizeManualPayments(w http.ResponseWriter, scope string) bool {
	if strings.EqualFold(scope, "any") {
		return true
	}
	helpers.WriteError(w, http.StatusForbidden, "forbidden", "Manual membership payment administration requires any scope.")
	return false
}

func (h handler) recordManualPayment(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil || !authorizeManualPayments(w, session.AccessScope) {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		Amount    int64  `json:"amount_minor"`
		Date      string `json:"received_on"`
		Reference string `json:"deposit_reference"`
	}
	if err := helpers.DecodeJSONBody(r, &input); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid membership payment details.")
		return
	}
	input.Reference = strings.TrimSpace(input.Reference)
	received, err := time.Parse(time.DateOnly, input.Date)
	if err != nil || received.Year() < 1 || input.Amount < 1 || input.Amount >= 50 ||
		len(input.Reference) == 0 || len(input.Reference) > 200 {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_payment", "Enter the exact received amount, payment date, and deposit reference.")
		return
	}
	result, err := h.store.RecordManualPayment(r.Context(), id, session.UserID, input.Amount, input.Date, input.Reference)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	switch result {
	case "confirmed":
		w.WriteHeader(http.StatusNoContent)
	case "missing":
		helpers.WriteError(w, http.StatusNotFound, "not_found", "Manual membership payment not found.")
	case "invalid_payment":
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_payment", "The amount or received date does not match the pending payment.")
	case "payment_reference_used":
		helpers.WriteError(w, http.StatusConflict, "payment_reference_used", "That deposit reference has already been recorded.")
	default:
		helpers.WriteError(w, http.StatusConflict, "payment_unavailable", "This membership payment cannot be recorded. Refresh and review the record.")
	}
}
