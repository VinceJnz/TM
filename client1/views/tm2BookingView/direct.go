package tm2BookingView

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"client1/v2/app/api"
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
)

func (v *View) renderDirect() {
	startGroup, start := viewHelpers.StringEdit("", v.doc, "Start date", "date", "tm2-direct-start")
	endGroup, end := viewHelpers.StringEdit("", v.doc, "End date (excluded)", "date", "tm2-direct-end")
	quantityGroup, quantity := viewHelpers.StringEdit("1", v.doc, "Quantity", "number", "tm2-direct-quantity")
	start.Set("required", true)
	end.Set("required", true)
	quantity.Set("required", true)
	quantity.Set("min", "1")
	quantity.Set("step", "1")
	choices := v.doc.Call("createElement", "div")
	selected := v.doc.Call("createElement", "select")
	selected.Set("id", "tm2-direct-offer")
	selected.Set("required", true)
	choiceGroup := v.doc.Call("createElement", "div")
	choiceGroup.Set("className", "input-group")
	choiceGroup.Call("append", viewHelpers.Label(v.doc, "Product variant", "tm2-direct-offer"), selected, choices)
	offers := map[string]api.TM2DirectOffer{}
	var form js.Value
	submit := viewHelpers.SubmitButton(v.doc, "Save and review booking", "")
	viewHelpers.StyleButtonPrimary(submit)
	offerChanged := func() {
		offer, found := offers[selected.Get("value").String()]
		endGroup.Set("hidden", found && offer.ChargeUnit == "once")
		end.Set("required", !found || offer.ChargeUnit != "once")
		submit.Set("disabled", !found)
	}
	var loadOffers func()
	loadOffers = func() {
		offers = map[string]api.TM2DirectOffer{}
		selected.Set("textContent", "")
		choices.Set("textContent", "")
		offerChanged()
		day := start.Get("value").String()
		if day == "" {
			v.lookup.Cancel()
			return
		}
		choices.Set("textContent", "Loading products…")
		ticket := v.lookup.Start()
		go func() {
			var items []api.TM2DirectOffer
			err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, "/tm2/direct-offers?date="+url.QueryEscape(day), &items, nil)
			if !ticket.Finish(err) {
				return
			}
			choices.Set("textContent", "")
			if err != nil {
				viewHelpers.RenderRetry(choices, loadOffers)
				return
			}
			if len(items) == 0 {
				choices.Set("textContent", "No eligible products for this date.")
				return
			}
			sort.SliceStable(items, func(i, j int) bool {
				return strings.ToLower(items[i].ProductName+" "+items[i].VariantName) <
					strings.ToLower(items[j].ProductName+" "+items[j].VariantName)
			})
			placeholder := v.doc.Call("createElement", "option")
			placeholder.Set("textContent", "Select a product")
			placeholder.Set("value", "")
			placeholder.Set("selected", true)
			placeholder.Set("disabled", true)
			selected.Call("appendChild", placeholder)
			for _, offer := range items {
				key := strconv.FormatInt(offer.ID, 10)
				offers[key] = offer
				option := v.doc.Call("createElement", "option")
				option.Set("value", key)
				option.Set("textContent", fmt.Sprintf("%s · %s · %s %s",
					offer.ProductName, offer.VariantName, price(offer.PriceMinor, offer.Currency), directUnit(offer.ChargeUnit)))
				selected.Call("appendChild", option)
			}
			offerChanged()
		}()
	}
	domEvents.Listen(start, "change", func(js.Value, []js.Value) any { loadOffers(); return nil })
	domEvents.Listen(selected, "change", func(js.Value, []js.Value) any { offerChanged(); return nil })
	form = viewHelpers.Form(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		if form.Call("getAttribute", "aria-busy").String() == "true" {
			return nil
		}
		offer, found := offers[selected.Get("value").String()]
		qty, err := strconv.ParseInt(quantity.Get("value").String(), 10, 32)
		if !found || err != nil || qty <= 0 {
			viewHelpers.Feedback(v.form, "Choose a product and enter a positive whole quantity.")
			return nil
		}
		begin := start.Get("value").String()
		finish := end.Get("value").String()
		if offer.ChargeUnit == "once" {
			parsed, err := time.Parse(time.DateOnly, begin)
			if err != nil {
				viewHelpers.Feedback(v.form, "Choose a valid purchase date.")
				return nil
			}
			finish = parsed.AddDate(0, 0, 1).Format(time.DateOnly)
		}
		v.saveDirect(form, api.TM2DirectDraft{VariantID: offer.ID, StartDate: begin, EndDate: finish,
			Quantity: int32(qty), PriceMinor: offer.PriceMinor, Currency: offer.Currency})
		return nil
	}, v.doc, "tm2-direct-booking")
	domEvents.Listen(form, "change", func(js.Value, []js.Value) any {
		form.Call("setAttribute", "data-admin-dirty", "")
		return nil
	})
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		go func() {
			if (!form.Call("hasAttribute", "data-admin-dirty").Bool() ||
				viewHelpers.Confirm(v.root, "Discard unsaved booking details?")) && form.Get("isConnected").Bool() {
				v.lookup.Cancel()
				v.editor.Close(true)
			}
		}()
		return nil
	}, v.doc, "Cancel", "")
	form.Call("append", startGroup, choiceGroup, endGroup, quantityGroup, viewHelpers.FormButtonRow(v.doc, submit, cancel))
	v.form.Call("appendChild", form)
	offerChanged()
	v.editor.Focus()
}

func directUnit(unit string) string {
	switch unit {
	case "night":
		return "per night"
	case "day":
		return "per day"
	default:
		return "each"
	}
}

func (v *View) saveDirect(form js.Value, input api.TM2DirectDraft) {
	viewHelpers.Pending(form, true)
	ticket := v.save.Start()
	go func() {
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, path+"/direct", nil, &input)
		if !ticket.Finish(err) {
			return
		}
		viewHelpers.Pending(form, false)
		if err != nil {
			v.showError(err, "The booking draft could not be saved. Please retry.")
			return
		}
		v.editor.Close(true)
		viewHelpers.Feedback(v.root, "Draft saved. Review the total before confirming or paying.")
		v.fetchPage()
	}()
}
