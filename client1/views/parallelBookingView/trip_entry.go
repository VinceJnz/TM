package parallelBookingView

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"syscall/js"
)

type tripEntryVariant struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	AmountMinor int64  `json:"amount_minor"`
}

func (v *View) tripEntryAdmin(ctx context.Context, row js.Value, id string) {
	if !v.app.HasAccess("bookingV2Organiser", []string{http.MethodPost}, []string{"any", "own"}) {
		return
	}
	v.inventoryDisclosure(row, "Publish entry variant", func(panel js.Value) {
		form := v.element(panel, "form", "")
		name := v.element(v.element(form, "label", "Entry variant name "), "input", "")
		name.Set("required", true)
		name.Set("maxLength", 200)
		amount := v.element(v.element(form, "label", "Price per person (NZ cents) "), "input", "")
		amount.Set("type", "number")
		amount.Set("min", 0)
		amount.Set("max", 99999999)
		amount.Set("required", true)
		v.inventorySubmit(ctx, form, "Publish entry variant", "/booking-v2/organiser/"+id+"/variants", func() any {
			price, err := strconv.ParseInt(amount.Get("value").String(), 10, 64)
			if err != nil {
				return nil
			}
			return struct {
				Name  string `json:"name"`
				Price int64  `json:"amount_minor"`
			}{name.Get("value").String(), price}
		}, func() { form.Call("reset"); v.status.Set("textContent", "Entry variant published.") })
	})
}

func (v *View) tripEntryMember(ctx context.Context, row js.Value, item trip, id string) {
	if item.Joined {
		v.element(row, "p", "Confirmed")
	}
	v.button(row, "View reservations", func(_ js.Value) { js.Global().Get("location").Set("hash", "/bookingv2reservations") })
	if !v.app.HasAccess("bookingV2", []string{http.MethodPost}, []string{"own", "any"}) {
		return
	}
	base := "/booking-v2/trips/" + id
	v.inventoryDisclosure(row, "Choose trip entry", func(panel js.Value) {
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
	selectVariant := v.element(v.element(form, "label", "Entry variant "), "select", "")
	selectVariant.Set("required", true)
	v.element(selectVariant, "option", "Choose an entry variant").Set("value", "")
	for _, variant := range variants {
		label := fmt.Sprintf("%s - NZ$%d.%02d per person", variant.Name, variant.AmountMinor/100, variant.AmountMinor%100)
		v.element(selectVariant, "option", label).Set("value", strconv.Itoa(variant.ID))
	}
	people, _ := v.pickPeople(ctx, form, base+"/people", 25, "Leave the selection empty to book for yourself. Choose people with the same entry variant together.")
	voucher := v.element(v.element(form, "label", "Voucher code (optional) "), "input", "")
	voucher.Set("maxLength", 40)
	acknowledged := func() bool { return false }
	if item.RequireAcknowledgement {
		check := v.element(v.element(form, "label", "I confirm the requirements for everyone selected "), "input", "")
		check.Set("type", "checkbox")
		check.Set("required", true)
		acknowledged = func() bool { return check.Get("checked").Bool() }
	}
	v.inventorySubmit(ctx, form, "Review trip price", base+"/quote", func() any {
		variantID, err := strconv.Atoi(selectVariant.Get("value").String())
		if err != nil {
			return nil
		}
		return struct {
			VariantID    int    `json:"variant_id"`
			People       []int  `json:"participant_ids,omitempty"`
			Acknowledged bool   `json:"requirements_acknowledged"`
			VoucherCode  string `json:"voucher_code,omitempty"`
		}{variantID, people(), acknowledged(), voucher.Get("value").String()}
	}, func() { js.Global().Get("location").Set("hash", "/bookingv2reservations") })
}
