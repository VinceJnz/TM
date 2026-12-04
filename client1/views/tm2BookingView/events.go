package tm2BookingView

import (
	"fmt"
	"net/http"
	"strconv"
	"syscall/js"

	"client1/v2/app/api"
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
)

const eventPath = "/tm2/events"

func (v *View) stopEventEditor() {
	if v.closeEvent != nil {
		v.closeEvent()
		v.closeEvent = nil
	}
}

func (v *View) showEvents(page httpProcessor.Page) {
	ticket := v.lookup.Start()
	v.form.Set("textContent", "Loading events…")
	go func() {
		var items []api.TM2BookableEvent
		err := v.app.HttpClient.PageRequestContext(ticket.Context, &page, http.MethodGet, eventPath, &items, nil)
		if !ticket.Finish(err) {
			return
		}
		v.form.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.form, func() { v.showEvents(page) })
		}
		for _, item := range items {
			row := v.doc.Call("createElement", "div")
			config := js.Global().Get("Object").New()
			config.Set("timeZone", item.TimeZone)
			config.Set("dateStyle", "medium")
			when := js.Global().Get("Date").New(float64(item.StartsAt.UnixMilli())).Call("toLocaleDateString", "en-NZ", config).String()
			btn := viewHelpers.Button(func(js.Value, []js.Value) any {
				v.openEvent(item, page)
				return nil
			}, v.doc, "Book "+item.Name, "")
			row.Call("append", item.Name+" · "+when, btn)
			if item.Description != "" {
				details := v.doc.Call("createElement", "p")
				details.Set("textContent", item.Description)
				row.Call("appendChild", details)
			}
			viewHelpers.LayoutAdminRecord(row)
			v.form.Call("appendChild", row)
		}
		if err == nil {
			viewHelpers.EmptyState(v.form, len(items))
			viewHelpers.PageControls(v.form, &page, len(items), func() { v.showEvents(page) })
		}
		close := viewHelpers.Button(func(js.Value, []js.Value) any {
			v.lookup.Cancel()
			v.editor.Close(true)
			return nil
		}, v.doc, "Back to TM2 bookings", "")
		v.form.Call("appendChild", close)
		v.editor.Focus()
	}()
}

func eventURL(id int64) string { return eventPath + "/" + strconv.FormatInt(id, 10) }

func (v *View) openEvent(event api.TM2BookableEvent, page httpProcessor.Page) {
	ticket := v.lookup.Start()
	v.form.Set("textContent", "Loading event booking…")
	go func() {
		var definition api.TM2EventBookingForm
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, eventURL(event.ID)+"/booking-form", &definition, nil)
		if !ticket.Finish(err) {
			return
		}
		v.form.Set("textContent", "")
		back := func() { v.showEvents(page) }
		if err != nil {
			viewHelpers.RenderRetry(v.form, func() { v.openEvent(event, page) })
			v.form.Call("appendChild", viewHelpers.Button(func(js.Value, []js.Value) any {
				back()
				return nil
			}, v.doc, "Back to events", ""))
			return
		}
		v.renderEventForm(definition, back)
	}()
}

func (v *View) renderEventForm(definition api.TM2EventBookingForm, back func()) {
	next := 0
	people := []*eventPersonEditor{}
	list := v.doc.Call("createElement", "div")
	var form js.Value
	markDirty := func() { form.Call("setAttribute", "data-admin-dirty", "") }
	v.closeEvent = func() {
		for _, editor := range people {
			editor.close()
		}
	}
	form = viewHelpers.Form(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		if form.Call("getAttribute", "aria-busy").String() == "true" {
			return nil
		}
		input := api.TM2EventBookingDraft{QuestionnaireRevisionID: definition.QuestionnaireRevisionID}
		for _, editor := range people {
			person, ok := editor.read()
			if !ok {
				viewHelpers.Feedback(v.form, "Load and choose eligible products for every participant.")
				return nil
			}
			input.People = append(input.People, person)
		}
		if len(input.People) == 0 {
			viewHelpers.Feedback(v.form, "Add at least one participant.")
			return nil
		}
		v.saveEventDraft(form, definition.ID, input)
		return nil
	}, v.doc, "tm2-event-booking")
	domEvents.Listen(form, "input", func(js.Value, []js.Value) any { markDirty(); return nil })
	add := func(self bool) {
		next++
		editor := v.eventPerson(definition, next, self)
		people = append(people, editor)
		remove := viewHelpers.Button(func(js.Value, []js.Value) any {
			for i, person := range people {
				if person == editor {
					person.close()
					person.root.Call("remove")
					people = append(people[:i], people[i+1:]...)
					break
				}
			}
			markDirty()
			return nil
		}, v.doc, "Remove participant", "")
		editor.root.Call("appendChild", remove)
		list.Call("appendChild", editor.root)
		if self {
			editor.load()
		}
	}
	add(true)
	addPerson := viewHelpers.Button(func(js.Value, []js.Value) any {
		add(false)
		markDirty()
		return nil
	}, v.doc, "Add participant", "")
	submit := viewHelpers.SubmitButton(v.doc, "Save and review event booking", "")
	viewHelpers.StyleButtonPrimary(submit)
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		go func() {
			if (!form.Call("hasAttribute", "data-admin-dirty").Bool() ||
				viewHelpers.Confirm(v.root, "Discard unsaved booking details?")) && form.Get("isConnected").Bool() {
				v.stopEventEditor()
				back()
			}
		}()
		return nil
	}, v.doc, "Back to events", "")
	heading := v.doc.Call("createElement", "h3")
	heading.Set("textContent", fmt.Sprintf("Book %s", definition.Name))
	form.Call("append", heading, list, addPerson, viewHelpers.FormButtonRow(v.doc, submit, cancel))
	v.form.Call("appendChild", form)
	v.editor.Focus()
}

func (v *View) saveEventDraft(form js.Value, eventID int64, draft api.TM2EventBookingDraft) {
	viewHelpers.Pending(form, true)
	ticket := v.save.Start()
	go func() {
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, eventURL(eventID)+"/bookings", nil, &draft)
		if !ticket.Finish(err) {
			return
		}
		viewHelpers.Pending(form, false)
		if err != nil {
			v.showError(err, "The event booking could not be saved. Please retry.")
			return
		}
		v.stopEventEditor()
		v.editor.Close(true)
		viewHelpers.Feedback(v.root, "Draft saved. Review the total before confirming or paying.")
		v.fetchPage()
	}()
}
