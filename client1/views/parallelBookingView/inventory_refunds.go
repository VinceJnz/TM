package parallelBookingView

import (
	"client1/v2/app/appCore"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"syscall/js"
)

const FinanceResource = "/bookingV2Finance"
const financePath = "/booking-v2/finance"

type inventoryPayment struct {
	ReservationID int    `json:"reservation_id"`
	InventoryName string `json:"inventory_name"`
	Guest         string `json:"guest"`
	AmountMinor   int64  `json:"amount_minor"`
	RefundedMinor int64  `json:"refunded_minor"`
}

func NewFinance(doc js.Value, app *appCore.AppCore) *View {
	v := New(doc, app, false)
	v.finance = true
	return v
}

func (v *View) financePage(ctx context.Context) {
	v.list = v.element(v.root, "div", "")
	v.loadFinance(ctx)
}

func (v *View) loadFinance(ctx context.Context) {
	v.status.Set("textContent", "Loading payments...")
	go func() {
		var items []inventoryPayment
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, financePath, &items, nil)
		if ctx.Err() != nil {
			return
		}
		v.list.Set("textContent", "")
		if err != nil {
			v.status.Set("textContent", "Could not load payments.")
			v.button(v.list, "Retry payments", func(button js.Value) { button.Set("disabled", true); v.loadFinance(ctx) })
			return
		}
		v.status.Set("textContent", "")
		if len(items) == 0 {
			v.element(v.list, "p", "No reservation payments.")
		}
		for _, item := range items {
			v.renderFinance(ctx, item)
		}
	}()
}

func (v *View) renderFinance(ctx context.Context, item inventoryPayment) {
	row := v.element(v.list, "article", "")
	v.element(row, "h3", item.InventoryName+" - "+item.Guest)
	v.element(row, "p", fmt.Sprintf("Reservation %d. Paid NZ$%d.%02d, refunded NZ$%d.%02d.",
		item.ReservationID, item.AmountMinor/100, item.AmountMinor%100, item.RefundedMinor/100, item.RefundedMinor%100))
	if !v.app.HasAccess("bookingV2Finance", []string{http.MethodPost}, []string{"any"}) || item.AmountMinor == item.RefundedMinor {
		return
	}
	form := v.element(row, "form", "")
	ref := v.element(v.element(form, "label", "Stripe refund reference "), "input", "")
	ref.Set("required", true)
	ref.Set("maxLength", 103)
	v.inventorySubmit(ctx, form, "Verify and record refund", financePath+"/"+strconv.Itoa(item.ReservationID)+"/refunds", func() any {
		return struct {
			ID string `json:"refund_id"`
		}{strings.TrimSpace(ref.Get("value").String())}
	}, func() { v.loadFinance(ctx) })
}
