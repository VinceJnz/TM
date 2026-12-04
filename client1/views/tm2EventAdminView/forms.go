package tm2EventAdminView

import (
	"fmt"
	"sort"
	"strconv"
	"syscall/js"

	"client1/v2/app/api"
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"github.com/shopspring/decimal"
)

func (v *View) form(id, action, endpoint, success string, payload func() any) js.Value {
	var form js.Value
	form = viewHelpers.Form(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		if form.Call("getAttribute", "aria-busy").String() != "true" {
			if data := payload(); data != nil {
				v.submit(form, endpoint, success, data)
			}
		}
		return nil
	}, v.doc, id)
	submit := viewHelpers.SubmitButton(v.doc, action, "")
	viewHelpers.StyleButtonPrimary(submit)
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		go func() {
			if (!form.Call("hasAttribute", "data-admin-dirty").Bool() ||
				viewHelpers.Confirm(v.root, "Discard unsaved event details?")) && form.Get("isConnected").Bool() {
				v.rowEditor.Close(true)
			}
		}()
		return nil
	}, v.doc, "Cancel", "")
	viewHelpers.StyleButtonSecondary(cancel)
	form.Call("appendChild", viewHelpers.FormButtonRow(v.doc, submit, cancel))
	return form
}

func fieldValue(input js.Value) string { return input.Get("value").String() }

func selectID(input js.Value) int {
	id, _ := strconv.Atoi(fieldValue(input))
	return id
}

func (v *View) selectField(label, id string, choices []api.TM2NamedChoice, multiple bool) (js.Value, js.Value) {
	selectBox := v.doc.Call("createElement", "select")
	selectBox.Set("id", id)
	selectBox.Set("required", true)
	selectBox.Set("multiple", multiple)
	v.setChoices(selectBox, choices)
	group := v.doc.Call("createElement", "div")
	group.Set("className", "input-group")
	group.Call("append", viewHelpers.Label(v.doc, label, id), selectBox)
	return group, selectBox
}

func (v *View) setChoices(selectBox js.Value, choices []api.TM2NamedChoice) {
	selectBox.Set("textContent", "")
	if !selectBox.Get("multiple").Bool() {
		option := v.doc.Call("createElement", "option")
		option.Set("textContent", "Select an option")
		option.Set("value", "")
		option.Set("disabled", true)
		option.Set("selected", true)
		selectBox.Call("appendChild", option)
	}
	for _, choice := range viewHelpers.AlphabeticalChoices(choices, func(c api.TM2NamedChoice) string { return c.Name }) {
		option := v.doc.Call("createElement", "option")
		option.Set("value", strconv.Itoa(choice.ID))
		option.Set("textContent", choice.Name)
		selectBox.Call("appendChild", option)
	}
}

func (v *View) renderDraft(choices api.TM2EventChoices) {
	name, nameInput := viewHelpers.StringEdit("", v.doc, "Event name", "text", "tm2-event-name")
	description, descriptionInput := viewHelpers.StringEdit("", v.doc, "Description", "text", "tm2-event-description")
	leader, leaderInput := v.selectField("Event leader", "tm2-event-leader", choices.Leaders, false)
	committee, committeeInput := v.selectField("Committee group", "tm2-event-committee", choices.Committees, false)
	zone, zoneInput := viewHelpers.StringEdit("Pacific/Auckland", v.doc, "Time zone", "text", "tm2-event-zone")
	start, startInput := viewHelpers.StringEdit("", v.doc, "Event start", "datetime-local", "tm2-event-start")
	end, endInput := viewHelpers.StringEdit("", v.doc, "Event end", "datetime-local", "tm2-event-end")
	opens, opensInput := viewHelpers.StringEdit("", v.doc, "Booking opens", "datetime-local", "tm2-event-opens")
	closes, closesInput := viewHelpers.StringEdit("", v.doc, "Booking closes", "datetime-local", "tm2-event-closes")
	cutoff, cutoffInput := viewHelpers.StringEdit("", v.doc, "Cancellation cutoff", "datetime-local", "tm2-event-cutoff")
	penalty, penaltyInput := viewHelpers.StringEdit("0", v.doc, "Late cancellation penalty (%)", "number", "tm2-event-penalty")
	retention, retentionInput := viewHelpers.StringEdit("6", v.doc, "Response retention (months)", "number", "tm2-event-retention")
	for _, input := range []js.Value{nameInput, zoneInput, startInput, endInput, opensInput, closesInput, cutoffInput, penaltyInput, retentionInput} {
		input.Set("required", true)
	}
	penaltyInput.Set("min", "0")
	penaltyInput.Set("max", "100")
	penaltyInput.Set("step", "0.01")
	retentionInput.Set("min", "1")
	retentionInput.Set("step", "1")

	form := v.form("tm2-event-draft", "Save event draft", path, "Event draft created.", func() any {
		penalty, err := decimal.NewFromString(fieldValue(penaltyInput))
		if err != nil || penalty.IsNegative() || penalty.GreaterThan(decimal.NewFromInt(100)) {
			viewHelpers.Feedback(v.editor, "Enter a cancellation penalty from 0 to 100 percent.")
			return nil
		}
		basisPoints := penalty.Shift(2)
		if !basisPoints.Equal(decimal.NewFromInt(basisPoints.IntPart())) {
			viewHelpers.Feedback(v.editor, "Use at most two decimal places for the penalty.")
			return nil
		}
		months, err := strconv.ParseInt(fieldValue(retentionInput), 10, 32)
		if err != nil || months <= 0 {
			viewHelpers.Feedback(v.editor, "Enter a positive whole number of months for response retention.")
			return nil
		}
		return api.TM2EventDraft{
			Name: fieldValue(nameInput), Description: fieldValue(descriptionInput), LeaderID: selectID(leaderInput),
			CommitteeID: selectID(committeeInput), TimeZone: fieldValue(zoneInput), StartsAt: fieldValue(startInput),
			EndsAt: fieldValue(endInput), BookingOpensAt: fieldValue(opensInput), BookingClosesAt: fieldValue(closesInput),
			CancellationCutoffAt: fieldValue(cutoffInput), CancellationPenaltyBPS: int(basisPoints.IntPart()),
			ResponseRetentionMonths: int(months),
		}
	})
	form.Call("prepend", name, description, leader, committee, zone, start, end, opens, closes, cutoff, penalty, retention)
	v.editor.Call("appendChild", form)
	nameInput.Call("focus")
}

func (v *View) renderReservation(event api.TM2Event, choices api.TM2EventChoices) {
	products := make([]api.TM2NamedChoice, 0, len(choices.Products))
	variantsByProduct := make(map[int][]api.TM2NamedChoice, len(choices.Products))
	for _, product := range choices.Products {
		products = append(products, api.TM2NamedChoice{ID: product.ID, Name: product.Name})
		variantsByProduct[product.ID] = product.Variants
	}
	product, productInput := v.selectField("Dated product", "tm2-event-product", products, false)
	variants, variantsInput := v.selectField("Variants offered on this event", "tm2-event-variants", nil, true)
	required, requiredInput := viewHelpers.BooleanEdit(true, v.doc, "Required per participant", "checkbox", "tm2-event-product-required")
	domEvents.Listen(productInput, "change", func(js.Value, []js.Value) any {
		v.setChoices(variantsInput, variantsByProduct[selectID(productInput)])
		return nil
	})
	form := v.form("tm2-event-reservation", "Save product reservation", eventPath(event.ID)+"/products", "Product reserved.", func() any {
		selected := variantsInput.Get("selectedOptions")
		ids := make([]int64, 0, selected.Length())
		for i := 0; i < selected.Length(); i++ {
			ids = append(ids, int64(selectID(selected.Index(i))))
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		return api.TM2EventProductAssignment{ProductID: int64(selectID(productInput)), VariantIDs: ids, Required: requiredInput.Get("checked").Bool()}
	})
	heading := v.doc.Call("createElement", "h3")
	heading.Set("textContent", fmt.Sprintf("Reserve product for %s", event.Name))
	form.Call("prepend", heading, product, variants, required)
	v.editor.Call("appendChild", form)
	productInput.Call("focus")
}

func (v *View) renderPublication(event api.TM2Event, choices api.TM2EventChoices) {
	field, revision := v.selectField("Questionnaire revision", "tm2-event-questionnaire", choices.Questionnaires, false)
	form := v.form("tm2-event-publication", "Publish event", eventPath(event.ID)+"/publish", "Event published.", func() any {
		return map[string]int64{"questionnaire_revision_id": int64(selectID(revision)), "version": event.Version}
	})
	heading := v.doc.Call("createElement", "h3")
	heading.Set("textContent", fmt.Sprintf("Publish %s", event.Name))
	form.Call("prepend", heading, field)
	v.editor.Call("appendChild", form)
	revision.Call("focus")
}
