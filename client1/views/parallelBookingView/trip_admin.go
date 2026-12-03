package parallelBookingView

import (
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"net/http"
	"strconv"
	"strings"
	"syscall/js"
)

const organiserPath = "/booking-v2/organiser"

func (v *View) renderOrganiserTrip(ctx context.Context, list js.Value, item trip) {
	row := v.element(list, "article", "")
	dates := item.Date
	if item.EndDate != item.Date {
		dates += " to " + item.EndDate
	}
	state := "Unpublished"
	if item.Published {
		state = "Published"
	}
	label := item.Title + " · " + dates + " · " + state
	if !item.PaidEntry {
		label += " · Free"
	}
	row.Set("textContent", label)
	id := strconv.Itoa(item.ID)
	canWrite := v.app.HasAccess("bookingV2Organiser", []string{http.MethodPost}, []string{"any"}) ||
		(item.LeaderID == v.app.GetUser().UserID && v.app.HasAccess("bookingV2Organiser", []string{http.MethodPost}, []string{"own"}))
	if canWrite {
		v.button(row, "Edit trip", func(button js.Value) {
			if v.rowEditor.Toggle(row, button) {
				v.tripDetailsForm(ctx, item)
			}
		})
		v.button(row, "Trip inventory", func(button js.Value) {
			if v.rowEditor.Toggle(row, button) {
				v.tripInventoryAdmin(ctx, v.editHost, item)
			}
		})
	}
	if item.PaidEntry {
		v.button(row, "Manage pricing", func(button js.Value) {
			if v.rowEditor.Toggle(row, button) {
				panel := v.element(v.editHost, "div", "")
				v.button(v.editHost, "Close pricing", func(_ js.Value) { v.closeEditor() })
				v.loadTripRates(ctx, panel, id, canWrite, func(hasRates bool) { item.HasVariants = hasRates })
			}
		})
	}
	if canWrite {
		label := "Publish trip"
		if item.Published {
			label = "Unpublish"
		}
		publication := v.button(row, label, func(button js.Value) {
			go v.changeTripPublication(ctx, row, button, item)
		})
		if !item.Published {
			viewHelpers.StyleButtonPrimary(publication)
		}
	}
	panel := v.doc.Call("createElement", "div")
	viewHelpers.AdminRecordFields(panel, viewHelpers.RecordField{Label: "Leader", Value: item.Leader})
	if item.Requirements != "" {
		v.element(panel, "p", item.Requirements).Set("className", "tm-booking-notes")
	}
	if item.LeaderApproval {
		v.tripApprovalQueue(ctx, panel, id)
	}
	v.inventoryDisclosure(panel, "Roster", func(panel js.Value) {
		var load func()
		load = func() {
			panel.Set("textContent", "Loading roster...")
			go func() {
				var names []string
				err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, organiserPath+"/"+id+"/roster", &names, nil)
				if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
					return
				}
				panel.Set("textContent", "")
				if err != nil {
					v.button(panel, "Retry roster", func(_ js.Value) { load() })
					return
				}
				if len(names) == 0 {
					v.element(panel, "p", "No confirmed attendees")
					return
				}
				roster := v.element(panel, "ul", "")
				for _, name := range names {
					v.element(roster, "li", name)
				}
			}()
		}
		load()
	})
	viewHelpers.LayoutDisclosureRecord(row, panel, "parallel-trip-"+id, func(bool) {})
}

func (v *View) closeEditor() bool {
	if v.editHost.Call("querySelector", "form[aria-busy=true]").Truthy() {
		return false
	}
	if v.editHost.Call("querySelector", "form[data-admin-dirty]").Truthy() &&
		!js.Global().Call("confirm", "Discard unsaved changes?").Bool() {
		return false
	}
	v.rowEditor.Close(true)
	return true
}

func (v *View) inlineCancel(form js.Value) {
	actions := form.Call("querySelector", ".form-button-row")
	v.button(actions, "Cancel", func(_ js.Value) { v.closeEditor() })
}

func (v *View) changeTripPublication(ctx context.Context, row, button js.Value, item trip) {
	if !v.closeEditor() {
		return
	}
	if item.Published && !viewHelpers.Confirm(row, "Unpublish this trip? New bookings will close. Existing bookings and payments will stay available.") {
		return
	}
	if ctx.Err() != nil || !row.Get("isConnected").Bool() {
		return
	}
	button.Set("disabled", true)
	v.root.Set("inert", true)
	err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, organiserPath+"/"+strconv.Itoa(item.ID)+"/publication", nil, struct {
		Version   int  `json:"version"`
		Published bool `json:"published"`
	}{item.Version, !item.Published})
	if ctx.Err() != nil {
		return
	}
	v.root.Set("inert", false)
	if err != nil {
		button.Set("disabled", false)
		v.tripEditError(ctx, v.status, err, "Could not change publication.")
		return
	}
	v.rowEditor.Close(false)
	v.load(ctx)
}

type tripFormData struct {
	Title                  string `json:"title"`
	Date                   string `json:"date"`
	EndDate                string `json:"end_date"`
	Requirements           string `json:"requirements"`
	Capacity               *int   `json:"max_participants"`
	RequireAcknowledgement bool   `json:"require_acknowledgement"`
	PaidEntry              bool   `json:"paid_entry"`
	LeaderApproval         bool   `json:"leader_approval"`
	InitialPrice           *int64 `json:"initial_price_minor,omitempty"`
	Version                int    `json:"version,omitempty"`
	Published              *bool  `json:"published,omitempty"`
}

func (v *View) tripDetailsForm(ctx context.Context, item trip) {
	form := v.element(v.editHost, "form", "")
	fields := v.element(form, "div", "")
	fields.Set("className", "tm-booking-fields")
	title := v.element(v.element(fields, "label", "Trip name "), "input", "")
	title.Set("required", true)
	title.Set("maxLength", 200)
	title.Set("value", item.Title)
	start := v.element(v.element(fields, "label", "Start date "), "input", "")
	end := v.element(v.element(fields, "label", "End date "), "input", "")
	for _, field := range []js.Value{start, end} {
		field.Set("type", "date")
	}
	start.Set("required", true)
	start.Set("value", item.Date)
	end.Set("value", item.EndDate)
	capacity := v.element(v.element(fields, "label", "Maximum participants "), "input", "")
	capacity.Set("type", "number")
	capacity.Set("min", 1)
	capacity.Set("max", 10000)
	if item.Capacity != nil {
		capacity.Set("value", *item.Capacity)
	}
	requirements := v.element(v.element(form, "label", "Fitness and equipment requirements "), "textarea", "")
	requirements.Set("maxLength", 4000)
	requirements.Set("value", item.Requirements)
	ack := v.element(v.element(fields, "label", "Require acknowledgement of the trip requirements "), "input", "")
	ack.Set("type", "checkbox")
	ack.Set("checked", item.RequireAcknowledgement)
	approval := v.element(v.element(fields, "label", "Require leader approval "), "input", "")
	approval.Set("type", "checkbox")
	approval.Set("checked", item.LeaderApproval)
	var booking, price js.Value
	if item.HasVariants {
		booking = v.element(v.element(fields, "label", "Entry "), "select", "")
		v.element(booking, "option", "Free booking").Set("value", "free")
		v.element(booking, "option", "Use entry options and prices").Set("value", "priced")
		if item.PaidEntry {
			booking.Set("value", "priced")
		}
	} else {
		label := v.element(fields, "label", "Price per person in NZ dollars ")
		price = v.element(label, "input", "")
		price.Set("inputMode", "decimal")
		price.Set("pattern", "[0-9]{1,6}(\\.[0-9]{1,2})?")
		price.Set("placeholder", "0.00")
		v.element(label, "small", "Enter 0 for free entry.")
	}
	if item.ID == 0 {
		v.element(form, "p", "You will be listed as trip leader.")
	}
	action := "Save changes"
	if item.ID == 0 {
		action = "Publish trip"
	}
	actions := v.element(form, "div", "")
	actions.Set("className", "form-button-row")
	save := v.element(actions, "button", action)
	save.Set("type", "submit")
	viewHelpers.StyleButtonPrimary(save)
	var draft js.Value
	if item.ID == 0 {
		draft = v.element(actions, "button", "Save draft")
		draft.Set("type", "submit")
	}
	v.button(actions, "Cancel", func(_ js.Value) { v.closeEditor() })
	status := v.element(form, "p", "")
	status.Call("setAttribute", "role", "status")
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		event := args[0]
		event.Call("preventDefault")
		data := tripFormData{
			Title: title.Get("value").String(), Date: start.Get("value").String(), EndDate: end.Get("value").String(),
			Requirements: requirements.Get("value").String(), RequireAcknowledgement: ack.Get("checked").Bool(),
			LeaderApproval: approval.Get("checked").Bool(), PaidEntry: item.PaidEntry, Version: item.Version,
		}
		if value := capacity.Get("value").String(); value != "" {
			limit, err := strconv.Atoi(value)
			if err != nil {
				status.Set("textContent", "Enter a whole-number participant limit.")
				return nil
			}
			data.Capacity = &limit
		}
		endpoint := organiserPath + "/" + strconv.Itoa(item.ID) + "/details"
		willBePublished := item.Published
		if item.ID == 0 {
			endpoint = organiserPath
			willBePublished = !event.Get("submitter").Equal(draft)
			data.Published = &willBePublished
		}
		if item.HasVariants {
			data.PaidEntry = booking.Get("value").String() == "priced"
		} else {
			value := strings.TrimSpace(price.Get("value").String())
			if value != "" || (willBePublished && item.PaidEntry) {
				minor, valid := dollarAmount(value, 99999999)
				if !valid {
					status.Set("textContent", "Enter an initial price in NZ dollars. Use 0 for free entry.")
					price.Call("focus")
					return nil
				}
				data.PaidEntry = minor > 0
				if data.PaidEntry {
					data.InitialPrice = &minor
				}
			}
		}
		form.Call("setAttribute", "aria-busy", "true")
		save.Set("disabled", true)
		if draft.Truthy() {
			draft.Set("disabled", true)
		}
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint, nil, data)
			if ctx.Err() != nil || !form.Get("isConnected").Bool() {
				return
			}
			form.Call("removeAttribute", "aria-busy")
			save.Set("disabled", false)
			if draft.Truthy() {
				draft.Set("disabled", false)
			}
			if err != nil {
				v.tripEditError(ctx, status, err, "Could not save the trip.")
				return
			}
			v.rowEditor.Close(true)
			v.load(ctx)
		}()
		return nil
	})
	v.rowEditor.Focus()
}

func (v *View) tripEditError(ctx context.Context, status js.Value, err error, fallback string) {
	v.reservationError(status, err, fallback)
	if apiErr := httpProcessor.FindAPIError(err); apiErr != nil && apiErr.Code == "stale_record" {
		v.button(status, "Reload trips", func(_ js.Value) {
			if v.closeEditor() {
				v.load(ctx)
			}
		})
	}
}

func (v *View) loadTripRates(ctx context.Context, panel js.Value, id string, canWrite bool, update func(bool)) {
	panel.Set("textContent", "Loading entry options...")
	go func() {
		path := organiserPath + "/" + id + "/variants"
		var rates []tripEntryVariant
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, path, &rates, nil)
		if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
			return
		}
		panel.Set("textContent", "")
		if err != nil {
			v.element(panel, "p", "Could not load entry options.")
			v.button(panel, "Retry prices", func(_ js.Value) { v.loadTripRates(ctx, panel, id, canWrite, update) })
			return
		}
		update(len(rates) != 0)
		if len(rates) == 0 {
			v.element(panel, "p", "No entry options yet.")
		}
		reload := func() { v.loadTripRates(ctx, panel, id, canWrite, update) }
		edit := v.element(panel, "div", "")
		open := func(render func()) {
			if edit.Call("querySelector", "form[aria-busy=true]").Truthy() {
				return
			}
			if !edit.Call("querySelector", "form[data-admin-dirty]").Truthy() ||
				js.Global().Call("confirm", "Discard the unsaved price?").Bool() {
				edit.Set("textContent", "")
				render()
				v.rowEditor.Focus()
			}
		}
		for _, rate := range rates {
			line := v.element(panel, "article", "")
			viewHelpers.AdminRecordFields(line, viewHelpers.RecordField{Label: "Entry option", Value: rate.Name},
				viewHelpers.RecordField{Label: "Current rate per person", Value: bookingMoney(rate.AmountMinor)})
			if canWrite {
				v.button(line, "Change rate", func(_ js.Value) {
					open(func() {
						line.Call("appendChild", edit)
						v.dollarPriceForm(ctx, edit, path+"/"+strconv.Itoa(rate.ID)+"/prices", "bookingV2Organiser", false, func(price inventoryPrice) {
							v.status.Set("textContent", rateReceipt(price))
							reload()
						})
					})
				})
			}
			viewHelpers.LayoutAdminRecord(line)
		}
		if canWrite {
			v.button(panel, "Add entry option", func(_ js.Value) {
				open(func() {
					panel.Call("appendChild", edit)
					v.tripEntryEditor(ctx, edit, id, reload)
				})
			})
		}
	}()
}
