package parallelBookingView

import (
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"net/http"
	"strconv"
	"syscall/js"
)

type inventoryVariant struct {
	AmountMinor    *int64 `json:"amount_minor,omitempty"`
	MemberStatusID *int   `json:"member_status_id,omitempty"`
	AgeGroupID     *int   `json:"age_group_id,omitempty"`
	SeasonID       *int   `json:"season_id,omitempty"`
	ID             int    `json:"id,omitempty"`
	Name           string `json:"name"`
	ChargingUnit   string `json:"charging_unit"`
	MemberOnly     bool   `json:"member_only"`
}

type inventoryPrice struct {
	EffectiveOn string `json:"effective_on"`
	AmountMinor int64  `json:"amount_minor"`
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
					if v.rowEditor.Open(heading, button) {
						v.variantForm(ctx, v.editHost, item.Kind, endpoint, func() { v.rowEditor.Close(true); reload() })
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
				if variant.MemberOnly {
					label += " · Members only"
				}
				line := v.element(panel, "article", label)
				v.managePrices(ctx, line, endpoint+"/"+strconv.Itoa(variant.ID)+"/prices", "bookingV2Inventory", canWrite)
				viewHelpers.LayoutAdminRecord(line)
			}
		}()
	}
	reload()
}

func (v *View) variantForm(ctx context.Context, parent js.Value, kind, endpoint string, reload func()) {
	form := v.element(parent, "form", "")
	name := v.element(v.element(form, "label", "Variant name "), "input", "")
	name.Set("required", true)
	name.Set("maxLength", 200)
	unit := v.element(v.element(form, "label", "Charging unit "), "select", "")
	units := []string{"night"}
	if kind == "equipment" {
		units = []string{"day", "week"}
	}
	for _, value := range units {
		v.element(unit, "option", value).Set("value", value)
	}
	memberOnly := v.element(v.element(form, "label", "Members only "), "input", "")
	memberOnly.Set("type", "checkbox")
	membership := v.element(v.element(form, "label", "Membership category "), "select", "")
	age := v.element(v.element(form, "label", "Age group "), "select", "")
	season := v.element(v.element(form, "label", "Season "), "select", "")
	for _, node := range []js.Value{membership, age, season} {
		v.element(node, "option", "Any").Set("value", "")
	}
	v.loadPricingOptions(ctx, form, membership, age, season)
	v.inventorySubmit(ctx, form, "Register variant", endpoint, func() any {
		if memberOnly.Get("checked").Bool() && optionID(membership) != nil {
			return nil
		}
		return inventoryVariant{Name: name.Get("value").String(), ChargingUnit: unit.Get("value").String(), MemberOnly: memberOnly.Get("checked").Bool(), MemberStatusID: optionID(membership), AgeGroupID: optionID(age), SeasonID: optionID(season)}
	}, reload)
}

func (v *View) managePrices(ctx context.Context, row js.Value, endpoint, resource string, canWrite bool) {
	label := "View rates"
	if canWrite {
		label = "Manage rates"
	}
	v.button(row, label, func(button js.Value) {
		if !v.rowEditor.Open(row, button) {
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
				for _, price := range prices {
					v.element(panel, "p", price.EffectiveOn+" · "+bookingMoney(price.AmountMinor)).Set("className", "tm-trip-meta")
				}
				if len(prices) == 0 {
					v.element(panel, "p", "No price published.")
				}
				if canWrite {
					v.dollarPriceForm(ctx, panel, endpoint, resource, reload)
					v.rowEditor.Focus()
				}
			}()
		}
		reload()
	})
}

func (v *View) inventorySubmit(ctx context.Context, form js.Value, label, endpoint string, payload func() any, reload func()) {
	actions := v.element(form, "div", "")
	actions.Set("className", "form-button-row")
	submit := v.element(actions, "button", label)
	submit.Set("type", "submit")
	viewHelpers.StyleButtonPrimary(submit)
	status := v.element(form, "p", "")
	status.Call("setAttribute", "role", "status")
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		data := payload()
		if data == nil {
			status.Set("textContent", "Check the values you entered.")
			return nil
		}
		submit.Set("disabled", true)
		form.Call("setAttribute", "aria-busy", "true")
		status.Set("textContent", "")
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint, nil, data)
			if ctx.Err() != nil || !form.Get("isConnected").Bool() {
				return
			}
			submit.Set("disabled", false)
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

func (v *View) loadPricingOptions(ctx context.Context, parent, membership, age, season js.Value) {
	status := v.element(parent, "p", "Loading eligibility choices...")
	status.Call("setAttribute", "role", "status")
	go func() {
		type choice struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		}
		var options struct {
			Memberships []choice `json:"memberships"`
			AgeGroups   []choice `json:"age_groups"`
			Seasons     []choice `json:"seasons"`
		}
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, inventoryPath+"/pricing-options", &options, nil)
		if ctx.Err() != nil || !parent.Get("isConnected").Bool() {
			return
		}
		if err != nil {
			status.Set("textContent", "Eligibility choices could not load.")
			v.button(status, "Retry eligibility choices", func(button js.Value) {
				button.Set("disabled", true)
				status.Call("remove")
				v.loadPricingOptions(ctx, parent, membership, age, season)
			})
			return
		}
		status.Set("textContent", "")
		for _, group := range []struct {
			node    js.Value
			choices []choice
		}{{membership, options.Memberships}, {age, options.AgeGroups}, {season, options.Seasons}} {
			for _, item := range group.choices {
				v.element(group.node, "option", item.Name).Set("value", strconv.Itoa(item.ID))
			}
		}
	}()
}
