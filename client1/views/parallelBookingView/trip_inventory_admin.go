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
	VariantID      int    `json:"variant_id"`
	InventoryID    int    `json:"inventory_id"`
	MemberStatusID *int   `json:"member_status_id,omitempty"`
	AgeGroupID     *int   `json:"age_group_id,omitempty"`
	AllocationID   *int   `json:"allocation_id,omitempty"`
	Offering       string `json:"offering"`
	Variant        string `json:"variant"`
	SKU            string `json:"sku"`
	Kind           string `json:"kind"`
	Units          int    `json:"units"`
	Offered        bool   `json:"offered"`
	TotalMinor     int64  `json:"total_minor"`
}

func (item tripInventoryOption) label() string {
	label := item.Offering + " · " + item.Variant
	if item.SKU != "" {
		label += " · " + item.SKU
	}
	return label
}

type tripInventoryCatalogue struct {
	Variants    []tripInventoryOption `json:"variants"`
	Allocations []allocation          `json:"allocations"`
	Choices     inventoryChoices      `json:"choices"`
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
	variants := v.element(v.element(fields, "label", "Inventory variant "), "select", "")
	variants.Set("required", true)
	v.element(variants, "option", "Choose an inventory variant").Set("value", "")
	items := map[string]tripInventoryOption{}
	canAllocate := v.app.HasAccess("bookingV2Inventory", []string{http.MethodPost}, []string{"any"})
	var offered []tripInventoryOption
	for _, item := range data.Variants {
		value := strconv.Itoa(item.VariantID)
		v.element(variants, "option", item.label()).Set("value", value)
		items[value] = item
		if item.Offered {
			offered = append(offered, item)
		}
	}
	membership := v.tripEligibilitySelect(fields, "Membership category", data.Choices.Memberships)
	age := v.tripEligibilitySelect(fields, "Age group", data.Choices.AgeGroups)
	lodge := v.element(form, "div", "")
	lodge.Set("className", "tm-booking-fields")
	allocations := v.element(v.element(lodge, "label", "Bed allocation "), "select", "")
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
		creating := allocations.Get("value").String() == "reserve"
		reserve.Set("hidden", !creating)
		for _, input := range []js.Value{beds, arrival, departure} {
			input.Set("required", creating)
			input.Set("disabled", !creating)
		}
	}
	loadVariant := func() {
		item := items[variants.Get("value").String()]
		membership.Set("value", choiceValue(item.MemberStatusID))
		age.Set("value", choiceValue(item.AgeGroupID))
		lodge.Set("hidden", item.Kind != "lodge")
		allocations.Set("textContent", "")
		v.element(allocations, "option", "Use available lodge stock").Set("value", "")
		for _, allocation := range data.Allocations {
			if allocation.InventoryID == item.InventoryID && (!allocation.Released || (item.AllocationID != nil && *item.AllocationID == allocation.ID)) {
				label := fmt.Sprintf("%d beds · %s to %s", allocation.Beds, allocation.Arrival, allocation.Departure)
				if allocation.Released {
					label += " · Released"
				}
				v.element(allocations, "option", label).Set("value", strconv.Itoa(allocation.ID))
			}
		}
		if item.Kind == "lodge" && trip.EndDate > trip.Date && canAllocate {
			v.element(allocations, "option", "Reserve beds").Set("value", "reserve")
		}
		allocations.Set("value", choiceValue(item.AllocationID))
		beds.Set("value", "")
		beds.Set("max", item.Units)
		arrival.Set("value", trip.Date)
		departure.Set("value", trip.EndDate)
		setReserveVisibility()
	}
	domEvents.Listen(variants, "change", func(_ js.Value, _ []js.Value) any { loadVariant(); return nil })
	domEvents.Listen(allocations, "change", func(_ js.Value, _ []js.Value) any { setReserveVisibility(); return nil })
	loadVariant()
	v.inventorySubmit(ctx, form, "Save trip variant", endpoint, func() any {
		item := items[variants.Get("value").String()]
		if item.VariantID == 0 {
			return nil
		}
		var hold *allocation
		if allocations.Get("value").String() == "reserve" {
			quantity, _ := strconv.Atoi(beds.Get("value").String())
			hold = &allocation{Beds: quantity, Arrival: arrival.Get("value").String(), Departure: departure.Get("value").String()}
		}
		return struct {
			VariantID int         `json:"variant_id"`
			Member    *int        `json:"member_status_id,omitempty"`
			Age       *int        `json:"age_group_id,omitempty"`
			Allocated *int        `json:"allocation_id,omitempty"`
			Reserve   *allocation `json:"reserve,omitempty"`
		}{item.VariantID, optionID(membership), optionID(age), optionID(allocations), hold}
	}, reload)
	if len(offered) == 0 {
		v.element(panel, "p", "No inventory is offered on this trip.")
	}
	for _, item := range offered {
		row := v.element(panel, "div", item.label())
		v.button(row, "Edit offer", func(_ js.Value) {
			if form.Call("hasAttribute", "data-admin-dirty").Bool() && !js.Global().Call("confirm", "Discard the current inventory edits?").Bool() {
				return
			}
			variants.Set("value", strconv.Itoa(item.VariantID))
			loadVariant()
			form.Call("removeAttribute", "data-admin-dirty")
			variants.Call("focus")
		})
		v.button(row, "Remove offer", func(button js.Value) {
			if !js.Global().Call("confirm", "Remove this offer from new trip bookings?").Bool() {
				return
			}
			button.Set("disabled", true)
			go func() {
				err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint, nil, map[string]any{"variant_id": item.VariantID, "remove": true})
				if ctx.Err() != nil || !row.Get("isConnected").Bool() {
					return
				}
				if err != nil {
					button.Set("disabled", false)
					v.reservationError(v.status, err, "Could not remove this offer.")
					return
				}
				reload()
			}()
		})
		viewHelpers.LayoutAdminRecord(row)
	}
}

func choiceValue(id *int) string {
	if id == nil {
		return ""
	}
	return strconv.Itoa(*id)
}

func (v *View) tripEligibilitySelect(parent js.Value, label string, choices []inventoryChoice) js.Value {
	field := v.element(v.element(parent, "label", label+" "), "select", "")
	v.element(field, "option", "Any").Set("value", "")
	for _, item := range choices {
		v.element(field, "option", item.Name).Set("value", strconv.Itoa(item.ID))
	}
	return field
}
