package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall/js"
)

const MembershipResource = "/bookingV2Membership"
const MembershipAdminResource = "/bookingV2MembershipAdmin"
const membershipPath = "/booking-v2/membership"
const membershipAdminPath = "/booking-v2/membership-admin"

type membershipPlan struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type memberChoice struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func NewMembership(doc js.Value, app *appCore.AppCore, admin bool) *View {
	v := New(doc, app, false)
	v.membershipAdmin = admin
	v.membership = !admin
	return v
}

func (v *View) membershipPage(ctx context.Context) {
	if v.reservationAccess(http.MethodPost) {
		panel := v.element(v.root, "div", "")
		v.loadMembershipPlans(ctx, panel, false)
	}
	v.list = v.element(v.root, "div", "")
	v.loadReservations(ctx)
}

func (v *View) membershipAdminPage(ctx context.Context) {
	tools := v.element(v.root, "div", "")
	tools.Set("className", "tm-booking-actions")
	v.editHost = v.doc.Call("createElement", "div")
	v.rowEditor.Mount(v.root, v.editHost)
	panel := v.element(v.root, "div", "")
	if v.app.HasAccess("bookingV2MembershipAdmin", []string{http.MethodPost}, []string{"any"}) {
		button := v.button(tools, "Add membership plan", func(trigger js.Value) {
			if v.rowEditor.Toggle(js.Undefined(), trigger) {
				v.membershipPlanForm(ctx, v.editHost, func() { v.rowEditor.Close(true); v.loadMembershipPlans(ctx, panel, true) })
				v.inlineCancel(v.editHost.Call("querySelector", "form"))
				v.rowEditor.Focus()
			}
		})
		viewHelpers.StyleButtonPrimary(button)
	}
	v.loadMembershipPlans(ctx, panel, true)
}

func (v *View) loadMembershipPlans(ctx context.Context, panel js.Value, admin bool) {
	endpoint := membershipPath + "/plans"
	if admin {
		endpoint = membershipAdminPath
	}
	panel.Set("textContent", "Loading membership plans...")
	go func() {
		var plans []membershipPlan
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint, &plans, nil)
		if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
			return
		}
		panel.Set("textContent", "")
		if err != nil {
			v.button(panel, "Retry membership plans", func(_ js.Value) { v.loadMembershipPlans(ctx, panel, admin) })
			return
		}
		if len(plans) == 0 {
			v.element(panel, "p", "No membership plans published.")
		}
		if admin {
			canWrite := v.app.HasAccess("bookingV2MembershipAdmin", []string{http.MethodPost}, []string{"any"})
			for _, plan := range plans {
				line := v.element(panel, "article", plan.Name+" · "+plan.Kind)
				v.managePrices(ctx, line, membershipAdminPath+"/"+strconv.Itoa(plan.ID)+"/prices", "bookingV2MembershipAdmin", canWrite, false)
				viewHelpers.LayoutAdminRecord(line)
			}
		} else if len(plans) > 0 {
			v.membershipOrderForm(ctx, panel, plans)
		}
	}()
}

func (v *View) membershipOrderForm(ctx context.Context, panel js.Value, plans []membershipPlan) {
	form := v.element(panel, "form", "")
	form.Set("className", "tm-card tm-booking-form tm-member-form")
	plan := v.element(v.element(form, "label", "Membership plan "), "select", "")
	plan.Set("id", "tm-new-membership-plan")
	plan.Set("required", true)
	v.element(plan, "option", "Choose membership plan").Set("value", "")
	for _, item := range plans {
		v.element(plan, "option", item.Name+" ("+item.Kind+")").Set("value", strconv.Itoa(item.ID))
	}
	starts := v.element(v.element(form, "label", "Coverage starts "), "input", "")
	starts.Set("id", "tm-new-membership-start")
	starts.Set("type", "date")
	starts.Set("required", true)
	voucher := v.element(v.element(form, "label", "Voucher code (optional) "), "input", "")
	voucher.Set("maxLength", 40)
	people, setPeople := v.pickPeople(ctx, form, membershipPath+"/people", 8, "Leave the selection empty to cover yourself. Select both people for a couple, or two to eight for a family.")
	v.setMembershipPeople = setPeople
	v.inventorySubmit(ctx, form, "Review membership price", membershipPath, func() any {
		id, err := strconv.Atoi(plan.Get("value").String())
		if err != nil {
			return nil
		}
		return struct {
			PlanID   int    `json:"plan_id"`
			StartsOn string `json:"starts_on"`
			People   []int  `json:"participant_ids,omitempty"`
			Voucher  string `json:"voucher_code,omitempty"`
		}{id, starts.Get("value").String(), people(), voucher.Get("value").String()}
	}, func() { v.loadReservations(ctx) })
}

func (v *View) pickPeople(ctx context.Context, form js.Value, endpoint string, limit int, help string) (func() []int, func([]memberChoice)) {
	details := v.element(form, "details", "")
	v.disclosureHeading(details, "Choose participants")
	v.element(details, "p", help)
	name := v.element(v.element(details, "label", "Participant name "), "input", "")
	name.Set("type", "search")
	name.Set("maxLength", 100)
	results := v.element(details, "div", "")
	list := v.element(details, "div", "")
	selected := []memberChoice{}
	var render func()
	render = func() {
		list.Set("textContent", "")
		for i, person := range selected {
			v.button(list, "Remove "+person.Name, func(_ js.Value) { selected = append(selected[:i], selected[i+1:]...); render() })
		}
	}
	v.button(details, "Find people", func(button js.Value) {
		term := strings.TrimSpace(name.Get("value").String())
		if len([]rune(term)) < 2 {
			results.Set("textContent", "Enter at least two characters.")
			return
		}
		button.Set("disabled", true)
		go func() {
			var people []memberChoice
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint+"?q="+url.QueryEscape(term), &people, nil)
			if ctx.Err() != nil {
				return
			}
			button.Set("disabled", false)
			results.Set("textContent", "")
			if err != nil {
				results.Set("textContent", "Could not search. Try again.")
				return
			}
			if len(people) == 0 {
				results.Set("textContent", "No matching people.")
			}
			for _, person := range people {
				v.button(results, "Add "+person.Name, func(_ js.Value) {
					if len(selected) >= limit {
						return
					}
					for _, item := range selected {
						if item.ID == person.ID {
							return
						}
					}
					selected = append(selected, person)
					render()
				})
			}
		}()
	})
	setPeople := func(items []memberChoice) { selected = items; render() }
	return func() []int {
		ids := make([]int, len(selected))
		for i, person := range selected {
			ids[i] = person.ID
		}
		return ids
	}, setPeople
}

func (v *View) membershipOrderDetails(ctx context.Context, row js.Value, endpoint string, item reservation) {
	v.inventoryDisclosure(row, "People covered", func(panel js.Value) {
		go func() {
			var people []memberChoice
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint+"/people", &people, nil)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				panel.Set("textContent", "Could not load covered people.")
				return
			}
			ul := v.element(panel, "ul", "")
			for _, person := range people {
				v.element(ul, "li", person.Name)
			}
		}()
	})
	if item.Status == "confirmed" && item.Departure != "" && v.reservationAccess(http.MethodPost) {
		v.button(row, "Renew membership", func(button js.Value) {
			button.Set("disabled", true)
			go func() {
				var people []memberChoice
				err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint+"/people", &people, nil)
				if ctx.Err() != nil {
					return
				}
				button.Set("disabled", false)
				if err != nil || v.setMembershipPeople == nil {
					v.status.Set("textContent", "Could not load details for renewal.")
					return
				}
				plan := v.root.Call("querySelector", "#tm-new-membership-plan")
				starts := v.root.Call("querySelector", "#tm-new-membership-start")
				if plan.Truthy() && starts.Truthy() {
					v.setMembershipPeople(people)
					plan.Set("value", strconv.Itoa(item.MembershipPlanID))
					starts.Set("value", item.Departure)
					plan.Call("focus")
				}
			}()
		})
	}
}

func (v *View) membershipPlanForm(ctx context.Context, panel js.Value, reload func()) {
	form := v.element(panel, "form", "")
	name := v.element(v.element(form, "label", "Plan name "), "input", "")
	name.Set("required", true)
	name.Set("maxLength", 200)
	kind := v.element(v.element(form, "label", "Coverage type "), "select", "")
	kind.Set("required", true)
	v.element(kind, "option", "Choose a coverage type").Set("value", "")
	for _, value := range []string{"individual", "couple", "family", "youth", "life"} {
		v.element(kind, "option", value).Set("value", value)
	}
	age := v.element(v.element(form, "label", "Age group (required for youth) "), "select", "")
	v.element(age, "option", "Any age group").Set("value", "")
	effective := v.element(v.element(form, "label", "Initial price effective from "), "input", "")
	effective.Set("required", true)
	effective.Set("type", "date")
	price := v.element(v.element(form, "label", "Initial price in NZ dollars "), "input", "")
	price.Set("required", true)
	price.Set("inputMode", "decimal")
	price.Set("pattern", "[0-9]{1,6}(\\.[0-9]{1,2})?")
	v.loadMembershipAges(ctx, form, age)
	v.inventorySubmit(ctx, form, "Publish membership plan", membershipAdminPath, func() any {
		minor, valid := dollarAmount(price.Get("value").String(), 99999999)
		groupID := optionID(age)
		if !valid || (kind.Get("value").String() == "youth" && groupID == nil) {
			return nil
		}
		return struct {
			Name       string         `json:"name"`
			Kind       string         `json:"kind"`
			AgeGroupID *int           `json:"age_group_id,omitempty"`
			Price      inventoryPrice `json:"price"`
		}{name.Get("value").String(), kind.Get("value").String(), groupID, inventoryPrice{EffectiveOn: effective.Get("value").String(), AmountMinor: minor}}
	}, reload)
}

func (v *View) loadMembershipAges(ctx context.Context, form, age js.Value) {
	status := v.element(form, "p", "Loading age groups...")
	go func() {
		var options struct {
			AgeGroups []memberChoice `json:"age_groups"`
		}
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, membershipAdminPath+"/pricing-options", &options, nil)
		if ctx.Err() != nil || !form.Get("isConnected").Bool() {
			return
		}
		if err != nil {
			status.Set("textContent", "Could not load age groups.")
			v.button(status, "Retry age groups", func(_ js.Value) { status.Call("remove"); v.loadMembershipAges(ctx, form, age) })
			return
		}
		status.Set("textContent", "")
		for _, group := range options.AgeGroups {
			v.element(age, "option", group.Name).Set("value", strconv.Itoa(group.ID))
		}
	}()
}
