package handlerBooking

import (
	"net/http"
	"strconv"
	"time"

	"api-server/v2/modelMethods/tm2cycles"
	stripe "github.com/stripe/stripe-go/v84"
)

func (h *Handler) membershipWebhook(w http.ResponseWriter, r *http.Request, session stripe.CheckoutSession, purchase string, expired bool, occurredAt time.Time) {
	id, err := strconv.ParseInt(purchase, 10, 64)
	if err != nil || id <= 0 || occurredAt.IsZero() || session.Mode != stripe.CheckoutSessionModePayment {
		http.Error(w, "invalid membership checkout", http.StatusBadRequest)
		return
	}
	store := tm2cycles.Store{DB: h.appConf.Db}
	if expired {
		if session.Status != stripe.CheckoutSessionStatusExpired {
			http.Error(w, "membership checkout has not expired", http.StatusBadRequest)
			return
		}
		err = store.ExpireCheckout(r.Context(), id, session.ID, occurredAt)
	} else {
		paid := session.PaymentStatus == stripe.CheckoutSessionPaymentStatusPaid ||
			(session.AmountTotal == 0 && session.PaymentStatus == stripe.CheckoutSessionPaymentStatusNoPaymentRequired)
		if session.Status != stripe.CheckoutSessionStatusComplete || !paid {
			http.Error(w, "membership checkout is unpaid", http.StatusBadRequest)
			return
		}
		var settled bool
		settled, err = store.FinalizeCheckout(r.Context(), id, session.ID, session.AmountTotal, string(session.Currency), occurredAt)
		if err == nil && !settled {
			http.Error(w, "membership payment does not match the purchase", http.StatusConflict)
			return
		}
	}
	if err != nil {
		http.Error(w, "membership payment update failed; retry required", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}
