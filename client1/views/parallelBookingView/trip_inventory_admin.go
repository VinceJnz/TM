package parallelBookingView

import (
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"syscall/js"
)

type tripInventoryOption struct {
	VariantID   int    `json:"variant_id"`
	InventoryID int    `json:"inventory_id"`
	Offering    string `json:"offering"`
	Variant     string `json:"variant"`
	SKU         string `json:"sku"`
	Kind        string `json:"kind"`
	Units       int    `json:"units"`
	TotalMinor  int64  `json:"total_minor"`
}

func (item tripInventoryOption) label() string {
	label := item.Offering + " · " + item.Variant
	if item.SKU != "" {
		label += " · " + item.SKU
	}
	return label
}

type tripInventoryCatalogue struct {
	Items       []tripInventoryItem `json:"items"`
	Allocations []allocation        `json:"allocations"`
}

type tripInventoryItem struct {
	inventory
	Offered bool `json:"offered"`
}

func (v *View) tripInventoryAdmin(ctx context.Context, host js.Value, trip trip) {
	endpoint := organiserPath + "/" + strconv.Itoa(trip.ID) + "/inventory"
	panel := v.element(host, "div", "")
	v.button(host, "Close trip inventory", func(_ js.Value) { v.closeEditor() })
	var load func()
	load = func() {
		panel.Set("textContent", "Loading trip inventory…")
		go func() {
			var data tripInventoryCatalogue
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint, &data, nil)
			if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
				return
			}
			panel.Set("textContent", "")
			if err != nil {
				v.reservationError(v.element(panel, "p", ""), err, "Could not load trip inventory.")
				v.button(panel, "Retry trip inventory", func(_ js.Value) { load() })
				return
			}
			v.tripInventoryAdminForm(ctx, panel, trip, endpoint, data, load)
		}()
	}
	load()
}

func (v *View) tripInventoryAdminForm(ctx context.Context, panel js.Value, trip trip, endpoint string, data tripInventoryCatalogue, reload func()) {
	form := v.element(panel, "form", "")
	fields := v.element(form, "div", "")
	fields.Set("className", "tm-booking-fields")
	stock := v.element(v.element(fields, "label", "Inventory item "), "select", "")
	stock.Set("required", true)
	v.element(stock, "option", "Choose an inventory item").Set("value", "")
	items := map[string]tripInventoryItem{}
	canAllocate := v.app.HasAccess("bookingV2Inventory", []string{http.MethodPost}, []string{"any"})
	var offered []tripInventoryItem
	for _, item := range data.Items {
		if item.Offered {
			offered = append(offered, item)
		}
		if !item.Retired {
			value := strconv.Itoa(item.ID)
			v.element(stock, "option", item.Name).Set("value", value)
			items[value] = item
		}
	}
	lodge := v.element(form, "div", "")
	lodge.Set("className", "tm-booking-fields")
	reserveBeds := v.element(v.element(lodge, "label", "Reserve lodge beds "), "input", "")
	reserveBeds.Set("type", "checkbox")
	reserve := v.element(lodge, "div", "")
	beds := v.element(v.element(reserve, "label", "Beds to reserve "), "input", "")
	beds.Set("type", "number")
	beds.Set("min", 1)
	arrival := v.element(v.element(reserve, "label", "Arrival "), "input", "")
	departure := v.element(v.element(reserve, "label", "Departure "), "input", "")
	for _, input := range []js.Value{arrival, departure} {
		input.Set("type", "date")
		input.Set("min", trip.Date)
		input.Set("max", trip.EndDate)
	}
	setReserveVisibility := func() {
		creating := !lodge.Get("hidden").Bool() && reserveBeds.Get("checked").Bool()
		reserve.Set("hidden", !creating)
		for _, input := range []js.Value{beds, arrival, departure} {
			input.Set("required", creating)
			input.Set("disabled", !creating)
		}
	}
	loadItem := func() {
		item := items[stock.Get("value").String()]
		lodge.Set("hidden", item.Kind != "lodge" || trip.EndDate <= trip.Date || !canAllocate)
		reserveBeds.Set("checked", false)
		beds.Set("value", "")
		beds.Set("max", item.Units)
		arrival.Set("value", trip.Date)
		departure.Set("value", trip.EndDate)
		setReserveVisibility()
	}
	domEvents.Listen(stock, "change", func(_ js.Value, _ []js.Value) any { loadItem(); return nil })
	domEvents.Listen(reserveBeds, "change", func(_ js.Value, _ []js.Value) any { setReserveVisibility(); return nil })
	loadItem()
	v.inventorySubmit(ctx, form, "Add inventory item", endpoint, func() any {
		item := items[stock.Get("value").String()]
		if item.ID == 0 {
			return nil
		}
		var hold *allocation
		if !reserve.Get("hidden").Bool() {
			quantity, _ := strconv.Atoi(beds.Get("value").String())
			hold = &allocation{Beds: quantity, Arrival: arrival.Get("value").String(), Departure: departure.Get("value").String()}
		}
		return struct {
			InventoryID int         `json:"inventory_id"`
			Reserve     *allocation `json:"reserve,omitempty"`
		}{item.ID, hold}
	}, reload)
	if len(offered) == 0 {
		v.element(panel, "p", "No inventory is offered on this trip.")
	}
	for _, item := range offered {
		label := item.Name
		if item.Retired {
			label += " · Retired"
		}
		row := v.element(panel, "div", label)
		for _, allocation := range data.Allocations {
			if allocation.InventoryID == item.ID && !allocation.Released {
				v.element(row, "p", fmt.Sprintf("%d beds reserved · %s to %s", allocation.Beds, allocation.Arrival, allocation.Departure))
			}
		}
		v.button(row, "Remove item", func(button js.Value) {
			if !js.Global().Call("confirm", "Remove this item from new trip bookings?").Bool() {
				return
			}
			button.Set("disabled", true)
			go func() {
				err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint, nil, map[string]any{"inventory_id": item.ID, "remove": true})
				if ctx.Err() != nil || !row.Get("isConnected").Bool() {
					return
				}
				if err != nil {
					button.Set("disabled", false)
					v.reservationError(v.status, err, "Could not remove this item.")
					return
				}
				reload()
			}()
		})
		viewHelpers.LayoutAdminRecord(row)
	}
}
