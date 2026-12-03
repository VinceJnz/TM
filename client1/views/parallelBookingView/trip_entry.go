package parallelBookingView

import (
	"context"
	"net/http"
	"strconv"
	"syscall/js"
)

type tripEntryVariant struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	AmountMinor int64  `json:"amount_minor"`
}

func tripRateLabel(amount int64) string {
	if amount == 0 {
		return "Free"
	}
	return bookingMoney(amount) + " per person"
}

func (v *View) tripEntryEditor(ctx context.Context, panel js.Value, id string, saved func()) {
	form := v.element(panel, "form", "")
	name := v.element(v.element(form, "label", "Entry variant name "), "input", "")
	name.Set("required", true)
	name.Set("maxLength", 200)
	amount := v.element(v.element(form, "label", "Price per person in NZ dollars "), "input", "")
	amount.Set("inputMode", "decimal")
	amount.Set("pattern", "[0-9]{1,6}(\\.[0-9]{1,2})?")
	amount.Set("required", true)
	v.inventorySubmit(ctx, form, "Publish entry variant", "/booking-v2/organiser/"+id+"/variants", func() any {
		price, ok := dollarAmount(amount.Get("value").String(), 99999999)
		if !ok {
			return nil
		}
		return struct {
			Name  string `json:"name"`
			Price int64  `json:"amount_minor"`
		}{name.Get("value").String(), price}
	}, func() { form.Call("reset"); saved() })
}

func (v *View) tripEntryMember(ctx context.Context, row js.Value, item trip, id string) {
	if item.Joined {
		v.element(row, "p", "Confirmed")
	}
	if v.list.Truthy() && v.bookingContext != nil {
		v.button(row, "View price reviews and bookings", func(_ js.Value) { v.list.Call("focus") })
	}
	if !item.Published || !v.app.HasAccess("bookingV2", []string{http.MethodPost}, []string{"own", "any"}) {
		return
	}
	base := "/booking-v2/trips/" + id
	v.inventoryDisclosure(row, "Book trip", func(panel js.Value) {
		var load func()
		load = func() {
			panel.Set("textContent", "Loading entry variants...")
			go func() {
				var variants []tripEntryVariant
				err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, base+"/variants", &variants, nil)
				if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
					return
				}
				panel.Set("textContent", "")
				if err != nil {
					v.button(panel, "Retry entry variants", func(_ js.Value) { load() })
					return
				}
				if len(variants) == 0 {
					v.element(panel, "p", "Entry variants are still being prepared.")
					return
				}
				v.tripEntryForm(ctx, panel, item, base, variants)
			}()
		}
		load()
	})
}

func (v *View) tripEntryForm(ctx context.Context, panel js.Value, item trip, base string, variants []tripEntryVariant) {
	form := v.element(panel, "form", "")
	form.Set("className", "tm-member-form")
	var selectVariant js.Value
	if len(variants) == 1 {
		v.element(form, "p", variants[0].Name+" · "+tripRateLabel(variants[0].AmountMinor)).Set("className", "tm-booking-context")
	} else {
		selectVariant = v.element(v.element(form, "label", "Entry option "), "select", "")
		selectVariant.Set("required", true)
		v.element(selectVariant, "option", "Choose an entry option").Set("value", "")
		for _, variant := range variants {
			label := variant.Name + " · " + tripRateLabel(variant.AmountMinor)
			v.element(selectVariant, "option", label).Set("value", strconv.Itoa(variant.ID))
		}
	}
	people, setPeople := v.pickPeople(ctx, form, base+"/people", 25, "Leave the selection empty to book for yourself. Choose people with the same entry variant together.")
	if item.HasInventory {
		v.button(form, "Use inventory participants", func(_ js.Value) { setPeople(v.inventoryParticipants(item.ID)) })
	}
	voucher := v.element(v.element(form, "label", "Voucher code (optional) "), "input", "")
	voucher.Set("maxLength", 40)
	acknowledged := func() bool { return false }
	if item.RequireAcknowledgement {
		check := v.element(v.element(form, "label", "I confirm the requirements for everyone selected "), "input", "")
		check.Set("type", "checkbox")
		check.Set("required", true)
		acknowledged = func() bool { return check.Get("checked").Bool() }
	}
	action := "Review trip price"
	if item.LeaderApproval {
		action = "Request leader approval"
	}
	v.inventorySubmit(ctx, form, action, base+"/quote", func() any {
		variantID := variants[0].ID
		if selectVariant.Truthy() {
			var err error
			variantID, err = strconv.Atoi(selectVariant.Get("value").String())
			if err != nil {
				return nil
			}
		}
		return struct {
			VariantID    int    `json:"variant_id"`
			People       []int  `json:"participant_ids,omitempty"`
			Acknowledged bool   `json:"requirements_acknowledged"`
			VoucherCode  string `json:"voucher_code,omitempty"`
		}{variantID, people(), acknowledged(), voucher.Get("value").String()}
	}, func() {
		if v.bookingContext != nil && v.reservationAccess(http.MethodGet) {
			v.loadReservations(ctx)
			v.list.Call("focus")
		}
	})
}

func (v *View) tripApprovalQueue(ctx context.Context, row js.Value, id string) {
	endpoint := "/booking-v2/organiser/" + id + "/approvals"
	v.inventoryDisclosure(row, "Attendance approvals", func(panel js.Value) {
		var load func()
		load = func() {
			panel.Set("textContent", "Loading approvals...")
			go func() {
				var items []struct {
					ID           int    `json:"id"`
					Booker       string `json:"booker"`
					Participants string `json:"participants"`
					Variant      string `json:"variant"`
				}
				err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint, &items, nil)
				if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
					return
				}
				panel.Set("textContent", "")
				if err != nil {
					v.button(panel, "Retry approvals", func(_ js.Value) { load() })
					return
				}
				if len(items) == 0 {
					v.element(panel, "p", "No requests awaiting approval.")
				}
				canReview := v.app.HasAccess("bookingV2Organiser", []string{http.MethodPost}, []string{"own", "any"})
				for _, item := range items {
					line := v.element(panel, "div", "Booked by "+item.Booker+" - "+item.Participants+" - "+item.Variant)
					if canReview {
						v.tripApprovalActions(ctx, line, endpoint+"/"+strconv.Itoa(item.ID), load)
					}
				}
			}()
		}
		load()
	})
}

func (v *View) tripApprovalActions(ctx context.Context, row js.Value, endpoint string, reload func()) {
	actions := v.element(row, "div", "")
	status := v.element(row, "p", "")
	status.Call("setAttribute", "role", "status")
	busy := false
	for _, decision := range []struct {
		label   string
		approve bool
	}{{"Approve attendance", true}, {"Decline attendance", false}} {
		v.button(actions, decision.label, func(_ js.Value) {
			if busy {
				return
			}
			if !decision.approve && !js.Global().Call("confirm", "Decline this attendance request?").Bool() {
				return
			}
			busy = true
			actions.Set("inert", true)
			go func() {
				input := struct {
					Approve bool `json:"approve"`
				}{Approve: decision.approve}
				err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint, nil, input)
				if ctx.Err() != nil {
					return
				}
				busy = false
				actions.Set("inert", false)
				if err != nil {
					v.reservationError(status, err, "Could not review the request.")
					return
				}
				reload()
			}()
		})
	}
}
