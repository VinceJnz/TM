package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"net/http"
	"strconv"
	"syscall/js"
)

const InventoryResource = "/bookingV2Inventory"
const inventoryPath = "/booking-v2/inventory"

type inventory struct {
	ID         int    `json:"id,omitempty"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Units      int    `json:"units"`
	CategoryID int    `json:"category_id,omitempty"`
	Location   string `json:"location,omitempty"`
	Retired    bool   `json:"retired,omitempty"`
	Version    int    `json:"version,omitempty"`
}

type inventoryCategory struct {
	ID   int    `json:"id,omitempty"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func inventoryLabel(item inventory) string {
	name := item.Name
	if item.Location != "" {
		name += " · " + item.Location
	}
	if item.Kind == "lodge" {
		name += " · " + strconv.Itoa(item.Units) + " beds"
	}
	return name
}

func (v *View) loadBookingCategories(ctx context.Context, status js.Value, path string, apply func([]inventoryCategory)) {
	status.Set("textContent", "Loading booking categories...")
	go func() {
		var items []inventoryCategory
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, path, &items, nil)
		if ctx.Err() != nil {
			return
		}
		status.Set("textContent", "")
		if err != nil {
			v.element(status, "p", "Could not load booking categories.")
			v.button(status, "Retry categories", func(_ js.Value) { v.loadBookingCategories(ctx, status, path, apply) })
			return
		}
		apply(items)
	}()
}

func NewInventory(doc js.Value, app *appCore.AppCore) *View {
	v := New(doc, app, false)
	v.inventory = true
	return v
}

func (v *View) inventoryPage(ctx context.Context) {
	tools := v.element(v.root, "div", "")
	tools.Set("className", "tm-booking-actions")
	v.editHost = v.doc.Call("createElement", "div")
	v.rowEditor.Mount(v.root, v.editHost)
	if v.app.HasAccess("bookingV2Inventory", []string{http.MethodPost}, []string{"any"}) {
		add := v.button(tools, "Add offering", func(button js.Value) {
			if !v.rowEditor.Toggle(js.Undefined(), button) {
				return
			}
			wait := v.element(v.editHost, "div", "")
			v.button(v.editHost, "Cancel", func(_ js.Value) { v.closeEditor() })
			v.loadBookingCategories(ctx, wait, inventoryPath+"/categories", func(items []inventoryCategory) {
				if !wait.Get("isConnected").Bool() {
					return
				}
				v.editHost.Set("textContent", "")
				v.inventoryForm(ctx, v.editHost, items)
				v.rowEditor.Focus()
			})
		})
		viewHelpers.StyleButtonPrimary(add)
		v.button(tools, "Add booking category", func(button js.Value) {
			if !v.rowEditor.Toggle(js.Undefined(), button) {
				return
			}
			form := v.element(v.editHost, "form", "")
			name := v.element(v.element(form, "label", "Category name "), "input", "")
			name.Set("required", true)
			name.Set("maxLength", 100)
			kind := v.element(v.element(form, "label", "Booking rules "), "select", "")
			kind.Set("required", true)
			v.element(kind, "option", "Choose booking rules").Set("value", "")
			v.element(kind, "option", "Nightly accommodation").Set("value", "lodge")
			v.element(kind, "option", "Daily or weekly equipment hire").Set("value", "equipment")
			v.inventorySubmit(ctx, form, "Add category", inventoryPath+"/categories", func() any {
				return inventoryCategory{Name: name.Get("value").String(), Kind: kind.Get("value").String()}
			}, func() { v.rowEditor.Close(true); v.loadInventory(ctx) })
			v.inlineCancel(form)
			v.rowEditor.Focus()
		})
	}
	v.list = v.element(v.root, "div", "")
	v.loadInventory(ctx)
}

func (v *View) loadInventory(ctx context.Context) {
	v.status.Set("textContent", "Loading inventory...")
	go func() {
		var items []inventory
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, inventoryPath, &items, nil)
		if ctx.Err() != nil {
			return
		}
		v.list.Set("textContent", "")
		if err != nil {
			v.status.Set("textContent", "Could not load inventory.")
			v.button(v.list, "Retry inventory", func(button js.Value) { button.Set("disabled", true); v.loadInventory(ctx) })
			return
		}
		v.status.Set("textContent", "")
		if len(items) == 0 {
			v.element(v.list, "p", "No offerings registered.").Set("className", "tm-empty")
		}
		for _, item := range items {
			label := inventoryLabel(item)
			if item.Kind == "equipment" {
				label += " · " + strconv.Itoa(item.Units) + " hire units"
			}
			if item.Retired {
				label += " · Retired"
			}
			row := v.element(v.list, "article", label)
			id := strconv.Itoa(item.ID)
			if v.app.HasAccess("bookingV2Inventory", []string{http.MethodPost}, []string{"any"}) {
				v.button(row, "Edit offering", func(button js.Value) {
					if !v.rowEditor.Toggle(row, button) {
						return
					}
					form := v.element(v.editHost, "form", "")
					name := v.element(v.element(form, "label", "Name "), "input", "")
					name.Set("required", true)
					name.Set("maxLength", 200)
					name.Set("value", item.Name)
					locationLabel := v.element(form, "label", "Location ")
					locationLabel.Set("hidden", item.Kind != "lodge")
					location := v.element(locationLabel, "input", "")
					location.Set("maxLength", 300)
					location.Set("value", item.Location)
					retired := v.element(v.element(form, "label", "Retire from member booking "), "input", "")
					retired.Set("type", "checkbox")
					retired.Set("checked", item.Retired)
					v.inventorySubmit(ctx, form, "Save offering", inventoryPath+"/"+strconv.Itoa(item.ID), func() any {
						return struct {
							Name     string `json:"name"`
							Location string `json:"location"`
							Retired  bool   `json:"retired"`
							Version  int    `json:"version"`
						}{name.Get("value").String(), location.Get("value").String(), retired.Get("checked").Bool(), item.Version}
					}, func() { v.rowEditor.Close(true); v.loadInventory(ctx) })
					v.inlineCancel(form)
					v.rowEditor.Focus()
				})
			}
			panel := v.doc.Call("createElement", "div")
			loaded := false
			viewHelpers.LayoutDisclosureRecord(row, panel, "parallel-stock-"+id, func(open bool) {
				if !open || loaded {
					return
				}
				loaded = true
				if item.Kind == "lodge" {
					location := item.Location
					if location == "" {
						location = "Not set"
					}
					viewHelpers.AdminRecordFields(panel, viewHelpers.RecordField{Label: "Location", Value: location}, viewHelpers.RecordField{Label: "Beds", Value: strconv.Itoa(item.Units)})
				} else {
					viewHelpers.AdminRecordFields(panel, viewHelpers.RecordField{Label: "Units", Value: strconv.Itoa(item.Units)})
				}
				v.variantList(ctx, panel, item)
				if item.Kind == "lodge" {
					v.allocationDisclosure(ctx, panel, item)
				}
			})
		}
	}()
}

func (v *View) inventoryForm(ctx context.Context, parent js.Value, categories []inventoryCategory) {
	form := v.element(parent, "form", "")
	kind := v.element(v.element(form, "label", "Category "), "select", "")
	v.element(kind, "option", "Choose a category").Set("value", "")
	categoriesByID := make(map[string]inventoryCategory, len(categories))
	for _, item := range categories {
		key := strconv.Itoa(item.ID)
		categoriesByID[key] = item
		v.element(kind, "option", item.Name).Set("value", key)
	}
	kind.Set("required", true)
	name := v.element(v.element(form, "label", "Name "), "input", "")
	name.Set("required", true)
	name.Set("maxLength", 200)
	locationLabel := v.element(form, "label", "Location ")
	locationLabel.Set("hidden", true)
	location := v.element(locationLabel, "input", "")
	location.Set("maxLength", 300)
	unitLabel := v.element(form, "label", "Number of units ")
	units := v.element(unitLabel, "input", "")
	updateLabels := func() {
		accommodation := categoriesByID[kind.Get("value").String()].Kind == "lodge"
		locationLabel.Set("hidden", !accommodation)
		label := "Number of units "
		if accommodation {
			label = "Number of beds "
		}
		unitLabel.Get("firstChild").Set("nodeValue", label)
	}
	domEvents.Listen(kind, "change", func(_ js.Value, _ []js.Value) any { updateLabels(); return nil })
	units.Set("type", "number")
	units.Set("min", 1)
	units.Set("max", 10000)
	units.Set("required", true)
	v.inventorySubmit(ctx, form, "Add offering", inventoryPath, func() any {
		count, err := strconv.Atoi(units.Get("value").String())
		if err != nil {
			return nil
		}
		category := categoriesByID[kind.Get("value").String()]
		item := inventory{Kind: category.Kind, CategoryID: category.ID, Name: name.Get("value").String(), Units: count}
		if category.Kind == "lodge" {
			item.Location = location.Get("value").String()
		}
		return item
	}, func() { v.rowEditor.Close(true); v.loadInventory(ctx) })
	v.inlineCancel(form)
}

type allocation struct {
	Released    bool   `json:"released,omitempty"`
	ID          int    `json:"id,omitempty"`
	InventoryID int    `json:"inventory_id,omitempty"`
	Trip        int    `json:"trip_id"`
	TripTitle   string `json:"trip_title,omitempty"`
	Arrival     string `json:"arrival"`
	Departure   string `json:"departure"`
	Beds        int    `json:"beds"`
}

func (v *View) allocationDisclosure(ctx context.Context, row js.Value, item inventory) {
	details := v.element(row, "details", "")
	v.element(details, "summary", "Trip allocations")
	panel := v.element(details, "div", "")
	endpoint := inventoryPath + "/" + strconv.Itoa(item.ID) + "/allocations"
	var load func()
	loaded := false
	load = func() {
		loaded = true
		panel.Set("textContent", "Loading allocations...")
		go func() {
			var allocations []allocation
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint, &allocations, nil)
			if ctx.Err() != nil {
				return
			}
			panel.Set("textContent", "")
			if err != nil {
				v.button(panel, "Retry allocations", func(_ js.Value) { load() })
				return
			}
			if len(allocations) == 0 {
				v.element(panel, "p", "No beds set aside for trips.")
			}
			for _, a := range allocations {
				line := v.element(panel, "div", a.TripTitle+" - "+a.Arrival+" to "+a.Departure+" - "+strconv.Itoa(a.Beds)+" beds")
				if a.Released {
					v.element(line, "span", " (released)")
					continue
				}
				if v.app.HasAccess("bookingV2Inventory", []string{http.MethodDelete}, []string{"any"}) {
					v.releaseAllocationButton(ctx, line, endpoint+"/"+strconv.Itoa(a.ID), load)
				}
			}
			if v.app.HasAccess("bookingV2Inventory", []string{http.MethodPost}, []string{"any"}) &&
				v.app.HasAccess("bookingV2Organiser", []string{http.MethodGet}, []string{"any"}) {
				v.allocationForm(ctx, panel, item.Units, endpoint, load)
			}
		}()
	}
	domEvents.Listen(details, "toggle", func(_ js.Value, _ []js.Value) any {
		if details.Get("open").Bool() && !loaded {
			load()
		}
		return nil
	})
}

func (v *View) allocationForm(ctx context.Context, panel js.Value, capacity int, endpoint string, reload func()) {
	form := v.element(panel, "form", "")
	selectTrip := v.element(v.element(form, "label", "Trip "), "select", "")
	selectTrip.Set("required", true)
	v.element(selectTrip, "option", "Choose a trip").Set("value", "")
	arrival := v.element(v.element(form, "label", "First night "), "input", "")
	departure := v.element(v.element(form, "label", "Departure date "), "input", "")
	for _, field := range []js.Value{arrival, departure} {
		field.Set("type", "date")
		field.Set("required", true)
	}
	beds := v.element(v.element(form, "label", "Beds to set aside "), "input", "")
	beds.Set("type", "number")
	beds.Set("min", 1)
	beds.Set("max", capacity)
	beds.Set("required", true)
	submit := v.element(form, "button", "Allocate lodge beds")
	submit.Set("type", "submit")
	submit.Set("disabled", true)
	status := v.element(form, "p", "Loading trips...")
	status.Call("setAttribute", "role", "status")
	var loadTrips func()
	loadTrips = func() {
		go func() {
			var trips []trip
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, "/booking-v2/organiser", &trips, nil)
			if ctx.Err() != nil || !form.Get("isConnected").Bool() {
				return
			}
			if err != nil {
				status.Set("textContent", "Could not load trips.")
				v.button(status, "Retry", func(_ js.Value) { status.Set("textContent", "Loading trips..."); loadTrips() })
				return
			}
			status.Set("textContent", "")
			for _, t := range trips {
				v.element(selectTrip, "option", t.Title+" ("+t.Date+" to "+t.EndDate+")").Set("value", strconv.Itoa(t.ID))
			}
			submit.Set("disabled", false)
		}()
	}
	loadTrips()
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		tripID, tripErr := strconv.Atoi(selectTrip.Get("value").String())
		count, countErr := strconv.Atoi(beds.Get("value").String())
		if tripErr != nil || countErr != nil {
			status.Set("textContent", "Choose a trip and enter the number of beds.")
			return nil
		}
		data := allocation{Trip: tripID, Arrival: arrival.Get("value").String(), Departure: departure.Get("value").String(), Beds: count}
		submit.Set("disabled", true)
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint, nil, data)
			if ctx.Err() != nil || !form.Get("isConnected").Bool() {
				return
			}
			submit.Set("disabled", false)
			if err != nil {
				status.Set("textContent", "Could not allocate beds. Check the trip dates and available beds.")
				return
			}
			reload()
		}()
		return nil
	})
}

func (v *View) releaseAllocationButton(ctx context.Context, row js.Value, path string, reload func()) {
	v.button(row, "Release unused beds", func(button js.Value) {
		if !js.Global().Call("confirm", "Release unused beds to general availability? Existing reservations will retain their places.").Bool() {
			return
		}
		button.Set("disabled", true)
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodDelete, path, nil, nil)
			if ctx.Err() != nil {
				return
			}
			button.Set("disabled", false)
			if err != nil {
				v.reservationError(v.status, err, "Could not release the allocation.")
				return
			}
			reload()
		}()
	})
}
