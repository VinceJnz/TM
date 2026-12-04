package tm2EventAdminView

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"syscall/js"
	"time"

	"client1/v2/app/api"
	"client1/v2/app/appCore"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
)

const Resource = "tm2Events"
const path = "/tm2/events/admin"

type View struct {
	doc, root, list, editor, addHost js.Value
	app                              *appCore.AppCore
	listLoad, formLoad, save         httpProcessor.LoadScope
	details                          []*httpProcessor.LoadScope
	page                             httpProcessor.Page
	rowEditor                        viewHelpers.RowEditor
}

func New(doc js.Value, app *appCore.AppCore) *View {
	return &View{doc: doc, app: app, root: doc.Call("createElement", "section")}
}

func (v *View) GetDiv() js.Value { return v.root }
func (v *View) Display()         { v.root.Set("hidden", false) }
func (v *View) Hide() {
	v.root.Set("hidden", true)
	v.ResetView()
}

func (v *View) ResetView() {
	v.listLoad.Cancel()
	v.formLoad.Cancel()
	v.save.Cancel()
	v.closeDetails()
	viewHelpers.CancelDialogs(v.root)
	v.root.Set("textContent", "")
	v.page = httpProcessor.Page{}
}

func (v *View) closeDetails() {
	for _, load := range v.details {
		load.Cancel()
	}
	v.details = nil
}

func (v *View) FetchItems() {
	v.ResetView()
	v.editor = v.doc.Call("createElement", "div")
	v.addHost = v.doc.Call("createElement", "div")
	v.list = v.doc.Call("createElement", "div")
	v.root.Call("appendChild", v.addHost)
	v.rowEditor.Mount(v.root, v.editor)
	v.root.Call("appendChild", v.list)
	v.renderAdd()
	v.fetchPage()
}

func (v *View) canWrite() bool {
	return v.app.HasAccess(Resource, []string{http.MethodPost}, []string{"any"})
}

func (v *View) renderAdd() {
	v.addHost.Set("textContent", "")
	if !v.canWrite() {
		return
	}
	add := v.action("Add event", js.Undefined(), func(choices api.TM2EventChoices) { v.renderDraft(choices) })
	v.addHost.Call("appendChild", add)
}

func (v *View) fetchPage() {
	v.closeDetails()
	if v.rowEditor.CloseIfInline() {
		v.formLoad.Cancel()
	}
	page := v.page.Snapshot()
	ticket := v.listLoad.Start()
	v.list.Set("textContent", "Loading events…")
	go func() {
		var items []api.TM2Event
		err := v.app.HttpClient.PageRequestContext(ticket.Context, &page, http.MethodGet, path, &items, nil)
		if !ticket.Finish(err) {
			return
		}
		v.page = page
		v.list.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.list, v.fetchPage)
			return
		}
		for _, item := range items {
			v.renderEvent(item)
		}
		viewHelpers.EmptyState(v.list, len(items))
		previous := v.page.Snapshot()
		viewHelpers.PageControls(v.list, &v.page, len(items), func() {
			if v.editor.Call("querySelector", "form[aria-busy=true]").Truthy() ||
				(v.editor.Call("querySelector", "form[data-admin-dirty]").Truthy() &&
					!js.Global().Call("confirm", "Discard unsaved event details?").Bool()) {
				v.page = previous
				return
			}
			v.rowEditor.Close(false)
			v.formLoad.Cancel()
			v.fetchPage()
		})
	}()
}

func (v *View) renderEvent(event api.TM2Event) {
	row := v.doc.Call("createElement", "div")
	row.Set("textContent", event.Name+" · "+displayTime(event.StartsAt, event.TimeZone)+" · "+event.State)
	if v.canWrite() && event.State == "draft" {
		row.Call("append",
			v.action("Reserve product", row, func(choices api.TM2EventChoices) { v.renderReservation(event, choices) }),
			v.action("Publish event", row, func(choices api.TM2EventChoices) { v.renderPublication(event, choices) }))
	}
	panel := v.doc.Call("createElement", "div")
	load := &httpProcessor.LoadScope{}
	v.details = append(v.details, load)
	viewHelpers.LayoutDisclosureRecord(row, panel, fmt.Sprintf("tm2-event-%d-details", event.ID), func(expanded bool) {
		if expanded {
			v.fetchProducts(panel, load, event.ID)
		} else {
			load.Cancel()
		}
	})
	v.list.Call("appendChild", row)
}

func displayTime(timestamp, zone string) string {
	parsed, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		return timestamp
	}
	options := js.Global().Get("Object").New()
	options.Set("timeZone", zone)
	options.Set("dateStyle", "medium")
	options.Set("timeStyle", "short")
	return js.Global().Get("Date").New(float64(parsed.UnixMilli())).Call("toLocaleString", "en-NZ", options).String()
}

func (v *View) fetchProducts(panel js.Value, load *httpProcessor.LoadScope, id int64) {
	ticket := load.Start()
	panel.Set("textContent", "Loading reserved products…")
	go func() {
		var items []api.TM2EventProductSummary
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, eventPath(id)+"/products", &items, nil)
		if !ticket.Finish(err) {
			return
		}
		panel.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(panel, func() { v.fetchProducts(panel, load, id) })
			return
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
		for _, product := range items {
			label := fmt.Sprintf("%s · %d reserved dates", product.Name, product.Dates)
			if product.Required {
				label += " · required"
			}
			entry := v.doc.Call("createElement", "p")
			entry.Set("textContent", label)
			panel.Call("appendChild", entry)
		}
		viewHelpers.EmptyState(panel, len(items))
	}()
}

func eventPath(id int64) string { return path + "/" + strconv.FormatInt(id, 10) }

func (v *View) action(label string, row js.Value, render func(api.TM2EventChoices)) js.Value {
	button := viewHelpers.Button(func(trigger js.Value, _ []js.Value) any {
		if v.rowEditor.Open(row, trigger) {
			v.loadChoices(render)
		}
		return nil
	}, v.doc, label, "")
	viewHelpers.Action(button, http.MethodPost)
	return button
}

func (v *View) loadChoices(render func(api.TM2EventChoices)) {
	ticket := v.formLoad.Start()
	v.editor.Set("textContent", "Loading event choices…")
	go func() {
		var choices api.TM2EventChoices
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, path+"/choices", &choices, nil)
		if !ticket.Finish(err) {
			return
		}
		v.editor.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.editor, func() { v.loadChoices(render) })
			return
		}
		render(choices)
	}()
}

func (v *View) submit(form js.Value, endpoint, success string, payload any) {
	viewHelpers.Pending(form, true)
	ticket := v.save.Start()
	go func() {
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, endpoint, nil, payload)
		if !ticket.Finish(err) {
			return
		}
		viewHelpers.Pending(form, false)
		if err != nil {
			message := "The event change could not be saved. Please retry."
			if typed := httpProcessor.FindAPIError(err); typed != nil {
				message = typed.Message
			}
			viewHelpers.Feedback(v.editor, message)
			return
		}
		v.rowEditor.Close(true)
		viewHelpers.Feedback(v.root, success)
		v.fetchPage()
	}()
}
