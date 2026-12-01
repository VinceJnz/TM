package handlerParallelBooking

import (
	"api-server/v2/app/services/inventorycheckout"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
)

var refundReference = regexp.MustCompile("^re_[A-Za-z0-9_]{1,100}$")

func (h Handler) inventoryPayments(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Finance administration required")
		return
	}
	items, err := h.store.InventoryPayments(r.Context())
	respond(w, 200, items, err)
}

func (h Handler) inventoryRefund(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Finance administration required")
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		RefundID string `json:"refund_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&input)
	input.RefundID = strings.TrimSpace(input.RefundID)
	if err != nil || decoder.Decode(new(any)) != io.EOF || !refundReference.MatchString(input.RefundID) {
		helpers.WriteError(w, 400, "invalid_refund", "Enter the provider refund reference")
		return
	}
	if h.app.PaymentSvc == nil || h.app.PaymentSvc.Client == nil {
		helpers.WriteError(w, 503, "provider_unavailable", "Payment service is unavailable")
		return
	}
	err = inventorycheckout.ConfirmRefund(r.Context(), h.store, h.app.PaymentSvc, id, session.UserID, input.RefundID)
	if errors.Is(err, parallelbooking.ErrInventoryRefund) {
		helpers.WriteError(w, 409, "refund_unavailable", "The refund is not confirmed or does not match the payment")
		return
	}
	respondReservation(w, 204, nil, err)
}

func (h Handler) openCheckouts(w http.ResponseWriter, r *http.Request) {
	if !h.financeAccess(w, r) {
		return
	}
	items, err := h.store.OpenOrderCheckouts(r.Context())
	respond(w, 200, items, err)
}

func (h Handler) reconcileOpenCheckout(w http.ResponseWriter, r *http.Request) {
	if !h.financeAccess(w, r) {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	if h.app.PaymentSvc == nil || h.app.PaymentSvc.Client == nil {
		helpers.WriteError(w, 503, "provider_unavailable", "Payment service is unavailable")
		return
	}
	owner, err := h.store.OpenOrderCheckoutOwner(r.Context(), id)
	if err != nil {
		respondReservation(w, 404, nil, err)
		return
	}
	payment := inventorycheckout.Service{Store: h.store, Provider: h.app.PaymentSvc}
	state, err := payment.Reconcile(r.Context(), id, owner)
	respondReservation(w, 200, map[string]string{"status": state}, err)
}

func (h Handler) financeAccess(w http.ResponseWriter, r *http.Request) bool {
	session := h.session(w, r)
	if session == nil {
		return false
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Finance administration required")
		return false
	}
	return true
}
