package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/views/utils/viewHelpers"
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
	v.editHost = v.doc.Call("createElement", "div")
	v.rowEditor.Mount(v.root, v.editHost)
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
	viewHelpers.AdminRecordFields(row, viewHelpers.RecordField{Label: "Booking", Value: item.InventoryName},
		viewHelpers.RecordField{Label: "Member", Value: item.Guest},
		viewHelpers.RecordField{Label: "Reservation", Value: strconv.Itoa(item.ReservationID)},
		viewHelpers.RecordField{Label: "Paid", Value: fmt.Sprintf("NZ$%d.%02d", item.AmountMinor/100, item.AmountMinor%100)},
		viewHelpers.RecordField{Label: "Refunded", Value: fmt.Sprintf("NZ$%d.%02d", item.RefundedMinor/100, item.RefundedMinor%100)})
	if v.app.HasAccess("bookingV2Finance", []string{http.MethodPost}, []string{"any"}) && item.AmountMinor != item.RefundedMinor {
		v.button(row, "Record refund", func(button js.Value) {
			if v.rowEditor.Toggle(row, button) {
				v.refundForm(ctx, item.ReservationID)
				v.rowEditor.Focus()
			}
		})
	}
	viewHelpers.LayoutAdminRecord(row)
}

func (v *View) refundForm(ctx context.Context, id int) {
	form := v.element(v.editHost, "form", "")
	ref := v.element(v.element(form, "label", "Stripe refund reference "), "input", "")
	ref.Set("required", true)
	ref.Set("maxLength", 103)
	v.inventorySubmit(ctx, form, "Verify and record refund", financePath+"/"+strconv.Itoa(id)+"/refunds", func() any {
		return struct {
			ID string `json:"refund_id"`
		}{strings.TrimSpace(ref.Get("value").String())}
	}, func() { v.rowEditor.Close(true); v.loadFinance(ctx) })
	v.inlineCancel(form)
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
