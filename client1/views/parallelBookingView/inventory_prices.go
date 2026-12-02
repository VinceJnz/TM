package parallelBookingView

import (
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"context"
	"fmt"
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
	v.element(details, "summary", title)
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

func (v *View) variantDisclosure(ctx context.Context, row js.Value, item inventory) {
	endpoint := inventoryPath + "/" + strconv.Itoa(item.ID) + "/variants"
	v.inventoryDisclosure(row, "Product variants", func(panel js.Value) {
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
				for _, variant := range variants {
					line := v.element(panel, "div", variant.Name+" - per "+variant.ChargingUnit)
					if variant.MemberOnly {
						v.element(line, "span", " (members only)")
					}
					v.priceDisclosure(ctx, line, endpoint+"/"+strconv.Itoa(variant.ID)+"/prices")
				}
				if len(variants) == 0 {
					v.element(panel, "p", "No variants registered.")
				}
				if v.app.HasAccess("bookingV2Inventory", []string{http.MethodPost}, []string{"any"}) {
					v.variantForm(ctx, panel, item.Kind, endpoint, reload)
				}
			}()
		}
		reload()
	})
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

func (v *View) priceDisclosure(ctx context.Context, row js.Value, endpoint string) {
	v.inventoryDisclosure(row, "Prices", func(panel js.Value) {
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
					v.element(panel, "p", fmt.Sprintf("%s - NZ$%d.%02d", price.EffectiveOn, price.AmountMinor/100, price.AmountMinor%100))
				}
				if len(prices) == 0 {
					v.element(panel, "p", "No price published.")
				}
				resource := "bookingV2Inventory"
				if v.membershipAdmin {
					resource = "bookingV2MembershipAdmin"
				}
				if v.app.HasAccess(resource, []string{http.MethodPost}, []string{"any"}) {
					v.priceForm(ctx, panel, endpoint, reload)
				}
			}()
		}
		reload()
	})
}

func (v *View) priceForm(ctx context.Context, parent js.Value, endpoint string, reload func()) {
	form := v.element(parent, "form", "")
	effective := v.element(v.element(form, "label", "Effective from "), "input", "")
	effective.Set("type", "date")
	effective.Set("required", true)
	amount := v.element(v.element(form, "label", "Price (NZ cents) "), "input", "")
	amount.Set("type", "number")
	amount.Set("min", 0)
	maximum := 10000000
	if v.membershipAdmin {
		maximum = 99999999
	}
	amount.Set("max", maximum)
	amount.Set("required", true)
	v.inventorySubmit(ctx, form, "Publish price", endpoint, func() any {
		minor, err := strconv.ParseInt(amount.Get("value").String(), 10, 64)
		if err != nil {
			return nil
		}
		return inventoryPrice{EffectiveOn: effective.Get("value").String(), AmountMinor: minor}
	}, reload)
}

func (v *View) inventorySubmit(ctx context.Context, form js.Value, label, endpoint string, payload func() any, reload func()) {
	submit := v.element(form, "button", label)
	submit.Set("type", "submit")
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
		status.Set("textContent", "")
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint, nil, data)
			if ctx.Err() != nil || !form.Get("isConnected").Bool() {
				return
			}
			submit.Set("disabled", false)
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
