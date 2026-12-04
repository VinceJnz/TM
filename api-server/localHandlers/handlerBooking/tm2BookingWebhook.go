package handlerBooking

import (
	"net/http"
	"strconv"
	"time"

	"api-server/v2/modelMethods/tm2bookings"
	stripe "github.com/stripe/stripe-go/v84"
)

func (h *Handler) tm2BookingWebhook(w http.ResponseWriter, r *http.Request, session stripe.CheckoutSession, attempt string, expired bool, occurredAt time.Time) {
	id, err := strconv.ParseInt(attempt, 10, 64)
	if err != nil || id <= 0 || occurredAt.IsZero() || session.Mode != stripe.CheckoutSessionModePayment {
		http.Error(w, "invalid TM2 checkout", http.StatusBadRequest)
		return
	}
	store := tm2bookings.Store{DB: h.appConf.Db}
	if expired {
		if session.Status != stripe.CheckoutSessionStatusExpired {
			http.Error(w, "TM2 checkout has not expired", http.StatusBadRequest)
			return
		}
		err = store.ExpireCheckout(r.Context(), id, session.ID, occurredAt)
	} else {
		if session.Status != stripe.CheckoutSessionStatusComplete || session.PaymentStatus != stripe.CheckoutSessionPaymentStatusPaid {
			http.Error(w, "TM2 checkout is unpaid", http.StatusBadRequest)
			return
		}
		var settled bool
		settled, err = store.SettleCheckout(r.Context(), id, session.ID, session.AmountTotal, string(session.Currency), occurredAt)
		if err == nil && !settled {
			http.Error(w, "TM2 payment does not match the booking", http.StatusConflict)
			return
		}
	}
	if err != nil {
		http.Error(w, "TM2 payment update failed; retry required", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}
