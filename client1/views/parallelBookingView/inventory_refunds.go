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
	v.inventoryDisclosure(v.root, "Open checkout attempts", func(panel js.Value) { v.loadOpenCheckouts(ctx, panel) })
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

func (v *View) loadOpenCheckouts(ctx context.Context, panel js.Value) {
	panel.Set("textContent", "Loading open checkouts...")
	go func() {
		var items []struct {
			ID          int    `json:"reservation_id"`
			Buyer       string `json:"buyer"`
			Product     string `json:"product"`
			AmountMinor int64  `json:"amount_minor"`
			Overdue     bool   `json:"overdue"`
			HasSession  bool   `json:"has_session"`
		}
		path := financePath + "/open-checkouts"
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, path, &items, nil)
		if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
			return
		}
		panel.Set("textContent", "")
		if err != nil {
			v.button(panel, "Retry open checkouts", func(_ js.Value) { v.loadOpenCheckouts(ctx, panel) })
			return
		}
		if len(items) == 0 {
			v.element(panel, "p", "No open checkout attempts.")
		}
		canReconcile := v.app.HasAccess("bookingV2Finance", []string{http.MethodPost}, []string{"any"})
		for _, item := range items {
			row := v.element(panel, "div", fmt.Sprintf("%s - %s, NZ$%d.%02d", item.Product, item.Buyer, item.AmountMinor/100, item.AmountMinor%100))
			if item.Overdue {
				v.element(row, "p", "Overdue")
			}
			if !item.HasSession {
				v.element(row, "p", "Provider session not yet attached")
			}
			if !canReconcile {
				continue
			}
			status := v.element(row, "p", "")
			status.Call("setAttribute", "role", "status")
			v.button(row, "Check payment status", func(button js.Value) {
				button.Set("disabled", true)
				go func() {
					var result struct {
						State string `json:"status"`
					}
					err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, path+"/"+strconv.Itoa(item.ID), &result, nil)
					if ctx.Err() != nil {
						return
					}
					button.Set("disabled", false)
					if err != nil {
						v.reservationError(status, err, "Could not check payment status.")
						return
					}
					if result.State == "open" {
						status.Set("textContent", "Payment remains open.")
						return
					}
					v.loadOpenCheckouts(ctx, panel)
					v.loadFinance(ctx)
				}()
			})
		}
	}()
}
