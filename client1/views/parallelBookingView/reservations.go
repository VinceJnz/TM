package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"syscall/js"
	"time"
)

const ReservationResource = "/bookingV2Reservations"
const reservationPath = "/booking-v2/reservations"

type reservation struct {
	TripEntry        bool      `json:"trip_entry"`
	MembershipPlanID int       `json:"membership_plan_id"`
	RefundedMinor    int64     `json:"refunded_minor"`
	ID               int       `json:"id"`
	InventoryName    string    `json:"inventory_name"`
	VariantName      string    `json:"variant_name"`
	Arrival          string    `json:"arrival"`
	Departure        string    `json:"departure"`
	Units            int       `json:"units"`
	DiscountMinor    int64     `json:"discount_minor"`
	TotalMinor       int64     `json:"total_minor"`
	Status           string    `json:"status"`
	ExpiresAt        time.Time `json:"expires_at"`
}

func NewReservations(doc js.Value, app *appCore.AppCore) *View {
	v := New(doc, app, false)
	v.reservations = true
	return v
}

func (v *View) reservationsPage(ctx context.Context) {
	if v.reservationAccess(http.MethodPost) {
		options := v.element(v.root, "div", "Loading inventory...")
		v.loadReservationOptions(ctx, options)
	}
	v.list = v.element(v.root, "div", "")
	v.loadReservations(ctx)
}

func (v *View) reservationAccess(method string) bool {
	resource := "bookingV2Reservations"
	if v.membership {
		resource = "bookingV2Membership"
	}
	return v.app.HasAccess(resource, []string{method}, []string{"own", "any"})
}

func (v *View) reservationError(status js.Value, err error, fallback string) {
	if apiErr := httpProcessor.FindAPIError(err); apiErr != nil && apiErr.Status < 500 && apiErr.Message != "" {
		status.Set("textContent", apiErr.Message)
		return
	}
	status.Set("textContent", fallback)
}

func (v *View) loadReservations(ctx context.Context) {
	v.status.Set("textContent", "Loading reservations...")
	go func() {
		var items []reservation
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, v.orderPath(), &items, nil)
		if ctx.Err() != nil {
			return
		}
		v.list.Set("textContent", "")
		if err != nil {
			v.status.Set("textContent", "Could not load your reservations.")
			v.button(v.list, "Retry reservations", func(button js.Value) { button.Set("disabled", true); v.loadReservations(ctx) })
			return
		}
		v.status.Set("textContent", "")
		if len(items) == 0 {
			if v.membership {
				v.element(v.list, "p", "No membership orders.")
			} else {
				v.element(v.list, "p", "No lodge or equipment reservations.")
			}
		}
		for _, item := range items {
			v.renderReservation(ctx, item)
		}
	}()
}

func (v *View) renderReservation(ctx context.Context, item reservation) {
	row := v.element(v.list, "article", "")
	row.Set("className", "tm-booking-card")
	v.element(row, "h3", item.InventoryName+" - "+item.VariantName)
	if v.membership {
		coverage := item.Arrival + " to " + item.Departure
		if item.Departure == "" {
			coverage = "Lifetime from " + item.Arrival
		}
		v.element(row, "p", fmt.Sprintf("%s, NZ$%d.%02d", coverage, item.TotalMinor/100, item.TotalMinor%100))
	} else if item.TripEntry {
		v.element(row, "p", fmt.Sprintf("%s, %d participant(s), NZ$%d.%02d", item.Arrival, item.Units, item.TotalMinor/100, item.TotalMinor%100))
	} else {
		v.element(row, "p", fmt.Sprintf("%s to %s, %d unit(s), NZ$%d.%02d", item.Arrival, item.Departure, item.Units, item.TotalMinor/100, item.TotalMinor%100))
	}
	if item.DiscountMinor > 0 {
		v.element(row, "p", fmt.Sprintf("Voucher discount NZ$%d.%02d", item.DiscountMinor/100, item.DiscountMinor%100))
	}
	labels := map[string]string{"awaiting_approval": "Awaiting leader approval", "declined": "Declined", "draft": "Price review", "confirmed": "Confirmed", "cancelled": "Cancelled", "pending_payment": "Payment pending"}
	state := labels[item.Status]
	if item.RefundedMinor > 0 {
		v.element(row, "p", fmt.Sprintf("Refunded NZ$%d.%02d", item.RefundedMinor/100, item.RefundedMinor%100))
		if item.RefundedMinor == item.TotalMinor {
			state = "Fully refunded"
		}
	}
	if item.Status == "draft" && !time.Now().Before(item.ExpiresAt) {
		state = "Quote expired"
	}
	v.element(row, "p", state)
	endpoint := v.orderPath() + "/" + strconv.Itoa(item.ID)
	if v.membership {
		v.membershipOrderDetails(ctx, row, endpoint, item)
	}
	v.reservationQuoteDisclosure(ctx, row, endpoint+"/quote", item.Units)
	run := func(method, label string) {
		v.button(row, label, func(button js.Value) {
			if method == http.MethodDelete && !js.Global().Call("confirm", "Cancel this reservation?").Bool() {
				return
			}
			button.Set("disabled", true)
			go func() {
				err := v.app.HttpClient.RequestContext(ctx, method, endpoint, nil, nil)
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					button.Set("disabled", false)
					v.reservationError(v.status, err, "Could not change the reservation.")
					return
				}
				v.loadReservations(ctx)
			}()
		})
	}
	if state == "Price review" {
		if item.TotalMinor == 0 && v.reservationAccess(http.MethodPost) {
			run(http.MethodPost, "Confirm free reservation")
		}
		if item.TotalMinor > 0 {
			if v.reservationAccess(http.MethodPost) {
				v.reservationPaymentActions(ctx, row, endpoint, false)
			}
		}
	}
	if item.Status == "pending_payment" && v.reservationAccess(http.MethodPost) {
		v.reservationPaymentActions(ctx, row, endpoint, true)
	}
	if v.reservationAccess(http.MethodDelete) && (item.Status == "draft" || item.Status == "awaiting_approval" || (item.Status == "confirmed" && item.TotalMinor == 0)) {
		run(http.MethodDelete, "Cancel reservation")
	}
}

func (v *View) loadReservationOptions(ctx context.Context, options js.Value) {
	go func() {
		var stock []inventory
		var allocations []allocation
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, reservationPath+"/inventory", &stock, nil)
		if err == nil {
			err = v.app.HttpClient.RequestContext(ctx, http.MethodGet, reservationPath+"/allocations", &allocations, nil)
		}
		if ctx.Err() != nil {
			return
		}
		options.Set("textContent", "")
		if err != nil {
			v.element(options, "p", "Could not load stock and trip allocations.")
			v.button(options, "Retry inventory", func(button js.Value) { button.Set("disabled", true); v.loadReservationOptions(ctx, options) })
			return
		}
		if len(stock) == 0 {
			v.element(options, "p", "No lodge or equipment stock is available.")
			return
		}
		v.reservationForm(ctx, options, stock, allocations)
	}()
}

func (v *View) reservationForm(ctx context.Context, parent js.Value, stock []inventory, allocations []allocation) {
	prefill := v.takeReservationTrip()
	form := v.element(parent, "form", "")
	chooseStock := v.element(v.element(form, "label", "Lodge or equipment "), "select", "")
	chooseStock.Set("required", true)
	v.element(chooseStock, "option", "Choose stock").Set("value", "")
	byID := make(map[int]inventory, len(stock))
	for _, item := range stock {
		byID[item.ID] = item
		v.element(chooseStock, "option", item.Name).Set("value", strconv.Itoa(item.ID))
	}
	chooseVariant := v.element(v.element(form, "label", "Variant "), "select", "")
	chooseVariant.Set("required", true)
	allocationLabel := v.element(form, "label", "Lodge allocation ")
	chooseAllocation := v.element(allocationLabel, "select", "")
	allocationLabel.Set("hidden", true)
	allocationByID := make(map[int]allocation, len(allocations))
	for _, a := range allocations {
		allocationByID[a.ID] = a
	}
	arrival := v.element(v.element(form, "label", "Start date "), "input", "")
	departure := v.element(v.element(form, "label", "End date (departure or return) "), "input", "")
	for _, field := range []js.Value{arrival, departure} {
		field.Set("type", "date")
		field.Set("required", true)
	}
	arrival.Set("value", prefill.Date)
	if end, err := time.Parse("2006-01-02", prefill.EndDate); err == nil {
		departure.Set("value", end.AddDate(0, 0, 1).Format("2006-01-02"))
	}
	units := v.element(v.element(form, "label", "Number of units "), "input", "")
	units.Set("type", "number")
	units.Set("value", 1)
	units.Set("min", 1)
	units.Set("required", true)
	voucher := v.element(v.element(form, "label", "Voucher code (optional) "), "input", "")
	voucher.Set("maxLength", 40)
	submit := v.element(form, "button", "Review price")
	submit.Set("type", "submit")
	submit.Set("disabled", true)
	status := v.element(form, "p", "")
	status.Call("setAttribute", "role", "status")
	var loadID int
	loadChoices := func() {
		loadID++
		ticket := loadID
		id, _ := strconv.Atoi(chooseStock.Get("value").String())
		item := byID[id]
		chooseVariant.Set("textContent", "")
		chooseAllocation.Set("textContent", "")
		v.element(chooseAllocation, "option", "General lodge availability").Set("value", "")
		allocationLabel.Set("hidden", item.Kind != "lodge")
		units.Set("readOnly", item.Kind == "lodge")
		units.Set("max", item.Units)
		if item.Kind == "lodge" {
			units.Set("value", 1)
		}
		for _, a := range allocations {
			if a.InventoryID == id {
				v.element(chooseAllocation, "option", a.TripTitle+" ("+a.Arrival+" to "+a.Departure+")").Set("value", strconv.Itoa(a.ID))
			}
		}
		submit.Set("disabled", true)
		if id == 0 {
			status.Set("textContent", "")
			return
		}
		status.Set("textContent", "Loading variants...")
		go func() {
			var variants []inventoryVariant
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, reservationPath+"/inventory/"+strconv.Itoa(id)+"/variants", &variants, nil)
			if ctx.Err() != nil || ticket != loadID {
				return
			}
			if err != nil {
				status.Set("textContent", "Could not load variants. Select the stock again to retry.")
				return
			}
			if len(variants) == 0 {
				status.Set("textContent", "No variants registered for this stock.")
				return
			}
			status.Set("textContent", "")
			v.element(chooseVariant, "option", "Choose a variant").Set("value", "")
			for _, variant := range variants {
				caption := variant.Name + " - per " + variant.ChargingUnit
				if variant.MemberOnly {
					caption += " (members only)"
				}
				v.element(chooseVariant, "option", caption).Set("value", strconv.Itoa(variant.ID))
			}
			submit.Set("disabled", false)
		}()
	}
	domEvents.Listen(chooseStock, "change", func(_ js.Value, _ []js.Value) any { loadChoices(); return nil })
	domEvents.Listen(chooseAllocation, "change", func(_ js.Value, _ []js.Value) any {
		id, _ := strconv.Atoi(chooseAllocation.Get("value").String())
		if a, ok := allocationByID[id]; ok {
			arrival.Set("value", a.Arrival)
			departure.Set("value", a.Departure)
		}
		return nil
	})
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		inventoryID, _ := strconv.Atoi(chooseStock.Get("value").String())
		variantID, _ := strconv.Atoi(chooseVariant.Get("value").String())
		count, _ := strconv.Atoi(units.Get("value").String())
		allocationID, _ := strconv.Atoi(chooseAllocation.Get("value").String())
		data := struct {
			InventoryID  int    `json:"inventory_id"`
			VoucherCode  string `json:"voucher_code,omitempty"`
			VariantID    int    `json:"variant_id"`
			AllocationID int    `json:"allocation_id,omitempty"`
			TripID       int    `json:"trip_id,omitempty"`
			Arrival      string `json:"arrival"`
			Departure    string `json:"departure"`
			Units        int    `json:"units"`
		}{InventoryID: inventoryID, VariantID: variantID, AllocationID: allocationID, TripID: allocationByID[allocationID].Trip,
			Arrival: arrival.Get("value").String(), Departure: departure.Get("value").String(), Units: count, VoucherCode: voucher.Get("value").String()}
		if byID[inventoryID].Kind == "equipment" {
			data.TripID = prefill.ID
		}
		submit.Set("disabled", true)
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, reservationPath, nil, data)
			if ctx.Err() != nil {
				return
			}
			submit.Set("disabled", false)
			if err != nil {
				v.reservationError(status, err, "Could not review this reservation.")
				return
			}
			status.Set("textContent", "Price review created below.")
			v.loadReservations(ctx)
		}()
		return nil
	})
}

const tripHirePrefillKey = "tm-trip-equipment-prefill"

func (v *View) appReservationTrip(item trip) {
	data, err := json.Marshal(trip{ID: item.ID, Date: item.Date, EndDate: item.EndDate})
	if err == nil {
		js.Global().Get("sessionStorage").Call("setItem", tripHirePrefillKey, string(data))
	}
}

func (v *View) takeReservationTrip() trip {
	storage := js.Global().Get("sessionStorage")
	data := storage.Call("getItem", tripHirePrefillKey)
	var item trip
	if data.Type() == js.TypeString {
		storage.Call("removeItem", tripHirePrefillKey)
		_ = json.Unmarshal([]byte(data.String()), &item)
	}
	return item
}

func (v *View) reservationPaymentActions(ctx context.Context, row js.Value, endpoint string, pending bool) {
	label := "Pay for reservation"
	if pending {
		label = "Resume checkout"
	}
	v.button(row, label, func(button js.Value) {
		button.Set("disabled", true)
		go func() {
			var result struct {
				URL string `json:"checkout_url"`
			}
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint+"/checkout", &result, nil)
			if ctx.Err() != nil {
				return
			}
			button.Set("disabled", false)
			if err != nil {
				v.reservationError(v.status, err, "Could not open checkout.")
				return
			}
			js.Global().Get("location").Call("assign", result.URL)
		}()
	})
	if pending {
		v.button(row, "Check payment status", func(button js.Value) {
			button.Set("disabled", true)
			go func() {
				var result struct {
					Status string `json:"status"`
				}
				err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint+"/reconcile", &result, nil)
				if ctx.Err() != nil {
					return
				}
				button.Set("disabled", false)
				if err != nil {
					v.reservationError(v.status, err, "Could not check payment status.")
					return
				}
				if result.Status == "open" {
					v.status.Set("textContent", "Payment has not yet been confirmed.")
					return
				}
				v.loadReservations(ctx)
			}()
		})
	}
}

func (v *View) reservationQuoteDisclosure(ctx context.Context, row js.Value, path string, quantity int) {
	v.inventoryDisclosure(row, "Price breakdown", func(panel js.Value) {
		var load func()
		load = func() {
			panel.Set("textContent", "Loading price breakdown...")
			go func() {
				var lines []struct {
					ChargeOn       string `json:"charge_on"`
					UnitPriceMinor int64  `json:"unit_price_minor"`
				}
				err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, path, &lines, nil)
				if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
					return
				}
				panel.Set("textContent", "")
				if err != nil {
					v.button(panel, "Retry price breakdown", func(_ js.Value) { load() })
					return
				}
				list := v.element(panel, "ul", "")
				for _, line := range lines {
					v.element(list, "li", fmt.Sprintf("%s - %d x NZ$%d.%02d", line.ChargeOn, quantity, line.UnitPriceMinor/100, line.UnitPriceMinor%100))
				}
			}()
		}
		load()
	})
}

func (v *View) orderPath() string {
	if v.membership {
		return membershipPath
	}
	return reservationPath
}
