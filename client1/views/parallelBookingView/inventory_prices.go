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
	"time"
)

type inventoryVariant struct {
	SKU            string          `json:"sku,omitempty"`
	InitialPrice   *inventoryPrice `json:"initial_price,omitempty"`
	AmountMinor    *int64          `json:"amount_minor,omitempty"`
	MemberStatusID *int            `json:"member_status_id,omitempty"`
	AgeGroupID     *int            `json:"age_group_id,omitempty"`
	SeasonID       *int            `json:"season_id,omitempty"`
	ID             int             `json:"id,omitempty"`
	Name           string          `json:"name"`
	ChargingUnit   string          `json:"charging_unit"`
	MemberOnly     bool            `json:"member_only"`
	Version        int             `json:"version,omitempty"`
}

type inventoryPrice struct {
	EffectiveOn    string `json:"effective_on"`
	AmountMinor    int64  `json:"amount_minor"`
	Draft          bool   `json:"draft,omitempty"`
	SeasonStartDay *int   `json:"season_start_day,omitempty"`
	SeasonLength   *int   `json:"season_length,omitempty"`
}

type inventoryChoice struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type inventoryChoices struct {
	Memberships []inventoryChoice `json:"memberships"`
	AgeGroups   []inventoryChoice `json:"age_groups"`
	Seasons     []inventoryChoice `json:"seasons"`
}

func inventoryChoiceName(items []inventoryChoice, id int) string {
	for _, item := range items {
		if item.ID == id {
			return item.Name
		}
	}
	return "Unavailable"
}

func (v *View) inventoryDisclosure(parent js.Value, title string, load func(js.Value)) {
	details := v.element(parent, "details", "")
	v.disclosureHeading(details, title)
	panel := v.element(details, "div", "")
	loaded := false
	domEvents.Listen(details, "toggle", func(_ js.Value, _ []js.Value) any {
		if details.Get("open").Bool() && !loaded {
			loaded = true
			load(panel)
		}
		return nil
	})
}

func (v *View) disclosureHeading(details js.Value, title string) {
	details.Get("classList").Call("add", "tm-booking-details", "tm-record-details")
	heading := v.element(details, "summary", title)
	heading.Set("className", "tm-disclosure")
	heading.Call("prepend", viewHelpers.DisclosureTriangle(v.doc))
}

func (v *View) variantList(ctx context.Context, parent js.Value, item inventory) {
	endpoint := inventoryPath + "/" + strconv.Itoa(item.ID) + "/variants"
	panel := v.element(parent, "div", "")
	canWrite := v.app.HasAccess("bookingV2Inventory", []string{http.MethodPost}, []string{"any"})
	var reload func()
	reload = func() {
		panel.Set("textContent", "Loading variants...")
		go func() {
			var variants []inventoryVariant
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint, &variants, nil)
			var choices inventoryChoices
			if err == nil {
				err = v.app.HttpClient.RequestContext(ctx, http.MethodGet, inventoryPath+"/pricing-options", &choices, nil)
			}
			if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
				return
			}
			panel.Set("textContent", "")
			if err != nil {
				v.button(panel, "Retry variants", func(_ js.Value) { reload() })
				return
			}
			heading := v.element(panel, "div", "Product variants")
			if canWrite {
				v.button(heading, "Add variant", func(button js.Value) {
					if v.rowEditor.Toggle(heading, button) {
						v.variantForm(ctx, v.editHost, item.Kind, endpoint, inventoryVariant{}, choices, func() { v.rowEditor.Close(true); reload() })
						v.inlineCancel(v.editHost.Call("querySelector", "form"))
						v.rowEditor.Focus()
					}
				})
			}
			viewHelpers.LayoutAdminRecord(heading)
			if len(variants) == 0 {
				v.element(panel, "p", "No variants registered.").Set("className", "tm-empty")
			}
			for _, variant := range variants {
				label := variant.Name + " · per " + variant.ChargingUnit
				if variant.SKU != "" {
					label += " · " + variant.SKU
				}
				if variant.MemberOnly {
					label += " · Members only"
				}
				line := v.element(panel, "article", label)
				variantPath := endpoint + "/" + strconv.Itoa(variant.ID)
				v.managePrices(ctx, line, variantPath+"/prices", "bookingV2Inventory", canWrite, variant.SeasonID != nil)
				if canWrite {
					v.button(line, "Edit variant", func(button js.Value) {
						if v.rowEditor.Toggle(line, button) {
							v.variantForm(ctx, v.editHost, item.Kind, variantPath, variant, choices, func() { v.rowEditor.Close(true); reload() })
							v.inlineCancel(v.editHost.Call("querySelector", "form"))
							v.rowEditor.Focus()
						}
					})
				}
				if v.app.HasAccess("bookingV2Inventory", []string{http.MethodDelete}, []string{"any"}) {
					remove := v.button(line, "Delete variant", func(button js.Value) {
						if v.closeEditor() {
							v.changeInventoryRecord(ctx, line, button, http.MethodDelete, variantPath+"?version="+strconv.Itoa(variant.Version), "Remove this variant from new bookings? Existing bookings will be kept.", reload)
						}
					})
					remove.Set("className", "btn btn-danger")
				}
				details := v.doc.Call("createElement", "div")
				sku := variant.SKU
				if sku == "" {
					sku = "Not set"
				}
				access := "Any booking user"
				if variant.MemberOnly {
					access = "Members only"
				} else if variant.MemberStatusID != nil {
					access = inventoryChoiceName(choices.Memberships, *variant.MemberStatusID)
				}
				fields := []viewHelpers.RecordField{
					{Label: "Part number (SKU)", Value: sku},
					{Label: "Charging unit", Value: variant.ChargingUnit},
					{Label: "Booking access", Value: access},
				}
				if variant.AgeGroupID != nil {
					fields = append(fields, viewHelpers.RecordField{Label: "Age restriction", Value: inventoryChoiceName(choices.AgeGroups, *variant.AgeGroupID)})
				}
				if variant.SeasonID != nil {
					fields = append(fields, viewHelpers.RecordField{Label: "Season", Value: inventoryChoiceName(choices.Seasons, *variant.SeasonID)})
				}
				viewHelpers.AdminRecordFields(details, fields...)
				viewHelpers.LayoutDisclosureRecord(line, details, "inventory-variant-"+strconv.Itoa(variant.ID), func(bool) {})
			}
		}()
	}
	reload()
}

func (v *View) variantForm(ctx context.Context, parent js.Value, kind, endpoint string, item inventoryVariant, choices inventoryChoices, reload func()) {
	form := v.element(parent, "form", "")
	description := v.element(v.element(form, "label", "Description "), "input", "")
	description.Set("required", true)
	description.Set("maxLength", 200)
	description.Set("value", item.Name)
	sku := v.element(v.element(form, "label", "Part number (SKU) "), "input", "")
	sku.Set("required", true)
	sku.Set("maxLength", 80)
	sku.Set("value", item.SKU)
	members := v.element(v.element(form, "label", "Members only "), "input", "")
	members.Set("type", "checkbox")
	members.Set("checked", item.MemberOnly)
	units := []string{"night"}
	if kind == "equipment" {
		units = []string{"day", "week"}
	}
	v.variantDescriptionBuilder(form, description, choices, units)

	var price, unit, draft js.Value
	var rangeFields *seasonalRateFields
	if item.ID == 0 {
		if len(units) > 1 {
			unit = v.element(v.element(form, "label", "Charge per "), "select", "")
			for _, value := range units {
				v.element(unit, "option", value).Set("value", value)
			}
		}
		label := "Initial price in NZ dollars (optional) "
		if kind == "lodge" {
			label = "Initial nightly price in NZ dollars (optional) "
		}
		price = v.element(v.element(form, "label", label), "input", "")
		price.Set("inputMode", "decimal")
		price.Set("pattern", "[0-9]{1,6}(\\.[0-9]{1,2})?")
		draft = v.element(v.element(form, "label", "Save initial price as draft "), "input", "")
		draft.Set("type", "checkbox")
		rangeFields = v.seasonalRateInputs(form, false)
	}
	action := "Add variant"
	if item.Version > 0 {
		action = "Save variant"
	}
	v.inventorySubmit(ctx, form, action, endpoint, func() any {
		result := inventoryVariant{
			Name: description.Get("value").String(), SKU: sku.Get("value").String(),
			ChargingUnit: item.ChargingUnit, MemberOnly: members.Get("checked").Bool(),
			MemberStatusID: item.MemberStatusID, AgeGroupID: item.AgeGroupID, SeasonID: item.SeasonID, Version: item.Version,
		}
		if result.MemberOnly {
			result.MemberStatusID = nil
		}
		if item.ID > 0 {
			return result
		}
		result.ChargingUnit = units[0]
		if unit.Truthy() {
			result.ChargingUnit = unit.Get("value").String()
		}
		start, length, valid := rangeFields.values()
		entered := price.Get("value").String()
		if !valid || (entered == "" && start != nil) {
			return nil
		}
		if entered != "" {
			minor, valid := dollarAmount(entered, 10000000)
			if !valid {
				return nil
			}
			result.InitialPrice = &inventoryPrice{AmountMinor: minor, Draft: draft.Get("checked").Bool(), SeasonStartDay: start, SeasonLength: length}
		}
		return result
	}, reload)
}

func (v *View) variantDescriptionBuilder(form, description js.Value, choices inventoryChoices, units []string) {
	if v.app.HasAccess("bookingV2Inventory", []string{http.MethodGet}, []string{"any"}) {
		v.inventoryDisclosure(form, "Build description", func(panel js.Value) {
			fields := v.element(panel, "div", "")
			fields.Set("className", "tm-booking-fields")
			memberships := append([]inventoryChoice{{Name: "Members only"}}, choices.Memberships...)
			var selects []js.Value
			for _, group := range []struct {
				label   string
				choices []inventoryChoice
			}{{"Season", choices.Seasons}, {"Membership", memberships}, {"Age range", choices.AgeGroups}} {
				selectField := v.element(v.element(fields, "label", group.label+" "), "select", "")
				v.element(selectField, "option", "Skip").Set("value", "")
				for _, item := range group.choices {
					v.element(selectField, "option", item.Name).Set("value", item.Name)
				}
				selects = append(selects, selectField)
			}
			coverage := v.element(v.element(fields, "label", "Coverage "), "select", "")
			v.element(coverage, "option", "Skip").Set("value", "")
			for _, unit := range units {
				label := "Per " + unit
				v.element(coverage, "option", label).Set("value", label)
			}
			selects = append(selects, coverage)
			v.element(panel, "p", "These choices build the description. Use Members only to restrict access.")
			v.button(panel, "Use description", func(_ js.Value) {
				parts := []string{}
				for _, field := range selects {
					if value := field.Get("value").String(); value != "" {
						parts = append(parts, value)
					}
				}
				if len(parts) == 0 {
					return
				}
				combined := strings.Join(parts, " · ")
				if len([]rune(combined)) > 200 {
					v.status.Set("textContent", "Choose a shorter description.")
					return
				}
				if current := description.Get("value").String(); current != "" && current != combined &&
					!js.Global().Call("confirm", "Replace the current description with these choices?").Bool() {
					return
				}
				description.Set("value", combined)
				description.Call("dispatchEvent", js.Global().Get("Event").New("input", map[string]any{"bubbles": true}))
				description.Call("focus")
			})
		})
	}
}

func (v *View) managePrices(ctx context.Context, row js.Value, endpoint, resource string, canWrite, seasonal bool) {
	label := "View rates"
	if canWrite {
		label = "Manage rates"
	}
	v.button(row, label, func(button js.Value) {
		if !v.rowEditor.Toggle(row, button) {
			return
		}
		panel := v.element(v.editHost, "div", "")
		v.button(v.editHost, "Close rates", func(_ js.Value) { v.closeEditor() })
		var reload func()
		reload = func() {
			panel.Set("textContent", "Loading prices...")
			go func() {
				var prices []inventoryPrice
				err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint, &prices, nil)
				if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
					return
				}
				panel.Set("textContent", "")
				if err != nil {
					v.button(panel, "Retry prices", func(_ js.Value) { reload() })
					return
				}
				v.renderRateHistory(ctx, panel, endpoint, resource, prices, reload)
				if len(prices) == 0 {
					v.element(panel, "p", "No price published.")
				}
				if canWrite {
					v.dollarPriceForm(ctx, panel, endpoint, resource, seasonal, reload)
					v.rowEditor.Focus()
				}
			}()
		}
		reload()
	})
}

func (v *View) renderRateHistory(ctx context.Context, panel js.Value, endpoint, resource string, prices []inventoryPrice, reload func()) {
	for _, price := range prices {
		label := price.EffectiveOn
		if label == "" {
			label = "Initial rate"
		}
		label += " · " + bookingMoney(price.AmountMinor)
		if price.Draft {
			label += " · Draft"
		}
		if price.SeasonStartDay != nil && price.SeasonLength != nil {
			start, end := *price.SeasonStartDay, (*price.SeasonStartDay+*price.SeasonLength-2)%365+1
			label += " · " + rateSeasonDay(start).Format("2 Jan") + " to " + rateSeasonDay(end).Format("2 Jan")
		}
		row := v.element(panel, "div", label)
		if price.Draft && resource == "bookingV2Inventory" {
			path := endpoint + "/" + price.EffectiveOn
			if v.app.HasAccess(resource, []string{http.MethodPost}, []string{"any"}) {
				v.button(row, "Publish draft", func(button js.Value) {
					v.changeInventoryRecord(ctx, row, button, http.MethodPost, path, "Publish this rate? It will apply from its effective date.", reload)
				})
			}
			if v.app.HasAccess(resource, []string{http.MethodDelete}, []string{"any"}) {
				v.button(row, "Delete draft", func(button js.Value) {
					v.changeInventoryRecord(ctx, row, button, http.MethodDelete, path, "Delete this draft price?", reload)
				})
			}
		}
		viewHelpers.LayoutAdminRecord(row)
	}
}

func rateSeasonDay(day int) time.Time {
	return time.Date(2001, time.January, day, 0, 0, 0, 0, time.UTC)
}

func (v *View) changeInventoryRecord(ctx context.Context, row, button js.Value, method, path, confirm string, reload func()) {
	if !js.Global().Call("confirm", confirm).Bool() {
		return
	}
	status := row.Call("querySelector", ":scope > [role=status]")
	if !status.Truthy() {
		status = v.element(row, "p", "")
		status.Call("setAttribute", "role", "status")
	}
	row.Set("inert", true)
	go func() {
		err := v.app.HttpClient.RequestContext(ctx, method, path, nil, nil)
		if ctx.Err() != nil || !row.Get("isConnected").Bool() {
			return
		}
		row.Set("inert", false)
		if err != nil {
			v.reservationError(status, err, "Could not save the change.")
			button.Call("focus")
			return
		}
		reload()
	}()
}

func (v *View) inventorySubmit(ctx context.Context, form js.Value, label, endpoint string, payload func() any, reload func()) {
	v.inventoryFormSubmit(ctx, form, label, endpoint, func(js.Value) any { return payload() }, reload)
}

func (v *View) inventoryFormSubmit(ctx context.Context, form js.Value, label, endpoint string, payload func(js.Value) any, reload func()) {
	actions := v.element(form, "div", "")
	actions.Set("className", "form-button-row")
	submit := v.element(actions, "button", label)
	submit.Set("type", "submit")
	viewHelpers.StyleButtonPrimary(submit)
	status := v.element(form, "p", "")
	status.Call("setAttribute", "role", "status")
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		data := payload(args[0].Get("submitter"))
		if data == nil {
			status.Set("textContent", "Check the values you entered.")
			return nil
		}
		for i := 0; i < actions.Get("children").Length(); i++ {
			actions.Get("children").Index(i).Set("disabled", true)
		}
		form.Call("setAttribute", "aria-busy", "true")
		status.Set("textContent", "")
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint, nil, data)
			if ctx.Err() != nil || !form.Get("isConnected").Bool() {
				return
			}
			for i := 0; i < actions.Get("children").Length(); i++ {
				actions.Get("children").Index(i).Set("disabled", false)
			}
			form.Call("removeAttribute", "aria-busy")
			if err != nil {
				v.reservationError(status, err, "Could not save. Check the values and try again.")
				if apiErr := httpProcessor.FindAPIError(err); apiErr != nil && apiErr.Code == "stale_record" {
					v.button(status, "Reload", func(_ js.Value) {
						if js.Global().Call("confirm", "Discard your edits and reload this offering?").Bool() {
							reload()
						}
					})
				}
				return
			}
			form.Call("removeAttribute", "data-admin-dirty")
			reload()
		}()
		return nil
	})
}

func optionID(selectEl js.Value) *int {
	value, err := strconv.Atoi(selectEl.Get("value").String())
	if err != nil {
		return nil
	}
	return &value
}
