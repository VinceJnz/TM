package tm2CycleView

import (
	"net/http"
	"syscall/js"

	"client1/v2/app/appCore"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
)

const Resource = "tm2MembershipCycles"
const apiPath = "/tm2/membership-cycles"

type dates struct {
	StartsOn string `json:"starts_on"`
	EndsOn   string `json:"ends_on"`
}

type View struct {
	doc, root, list js.Value
	app             *appCore.AppCore
	load, save      httpProcessor.LoadScope
	page            httpProcessor.Page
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
	v.load.Cancel()
	v.save.Cancel()
	v.root.Set("textContent", "")
	v.page = httpProcessor.Page{}
}

func (v *View) FetchItems() {
	v.ResetView()
	if v.app.HasAccess(Resource, []string{http.MethodPost}, []string{"any"}) {
		v.renderCreate()
	}
	v.list = v.doc.Call("createElement", "div")
	v.root.Call("appendChild", v.list)
	v.fetchPage()
}

func (v *View) fetchPage() {
	ticket := v.load.Start()
	page := v.page.Snapshot()
	v.list.Set("textContent", "Loading membership cycles…")
	go func() {
		var cycles []dates
		err := v.app.HttpClient.PageRequestContext(ticket.Context, &page, http.MethodGet, apiPath, &cycles, nil)
		if !ticket.Finish(err) {
			return
		}
		v.page = page
		v.list.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.list, v.fetchPage)
			return
		}
		for _, cycle := range cycles {
			row := v.doc.Call("createElement", "div")
			row.Set("textContent", cycle.StartsOn+" to "+cycle.EndsOn+" (end date excluded)")
			viewHelpers.LayoutAdminRecord(row)
			v.list.Call("appendChild", row)
		}
		viewHelpers.EmptyState(v.list, len(cycles))
		viewHelpers.PageControls(v.list, &v.page, len(cycles), v.fetchPage)
	}()
}

func (v *View) renderCreate() {
	startField, start := viewHelpers.StringEdit("", v.doc, "Start date", "date", "tm2-cycle-start")
	endField, end := viewHelpers.StringEdit("", v.doc, "End date (excluded)", "date", "tm2-cycle-end")
	start.Set("required", true)
	end.Set("required", true)
	var form, add js.Value
	form = viewHelpers.Form(func(_ js.Value, args []js.Value) interface{} {
		args[0].Call("preventDefault")
		if form.Call("getAttribute", "aria-busy").String() != "true" {
			v.create(form, add, dates{StartsOn: start.Get("value").String(), EndsOn: end.Get("value").String()})
		}
		return nil
	}, v.doc, "tm2-cycle-form")
	form.Set("hidden", true)
	add = viewHelpers.Button(func(js.Value, []js.Value) any {
		add.Set("hidden", true)
		form.Set("hidden", false)
		start.Call("focus")
		return nil
	}, v.doc, "Add membership cycle", "")
	viewHelpers.Action(add, http.MethodPost)
	submit := viewHelpers.SubmitButton(v.doc, "Save membership cycle", "")
	viewHelpers.StyleButtonPrimary(submit)
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		if !form.Call("hasAttribute", "data-admin-dirty").Bool() ||
			js.Global().Call("confirm", "Discard unsaved membership cycle dates?").Bool() {
			closeForm(form, add)
		}
		return nil
	}, v.doc, "Cancel", "")
	viewHelpers.StyleButtonSecondary(cancel)
	form.Call("append", startField, endField, viewHelpers.FormButtonRow(v.doc, submit, cancel))
	v.root.Call("append", add, form)
}

func (v *View) create(form, add js.Value, input dates) {
	viewHelpers.Pending(form, true)
	ticket := v.save.Start()
	go func() {
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, apiPath, nil, &input)
		if !ticket.Finish(err) {
			return
		}
		viewHelpers.Pending(form, false)
		if err != nil {
			message := "The membership cycle could not be saved. Please retry."
			if apiError := httpProcessor.FindAPIError(err); apiError != nil {
				message = apiError.Message
			}
			viewHelpers.Feedback(v.root, message)
			return
		}
		closeForm(form, add)
		viewHelpers.Feedback(v.root, "Membership cycle added.")
		v.fetchPage()
	}()
}

func closeForm(form, add js.Value) {
	form.Call("reset")
	form.Call("removeAttribute", "data-admin-dirty")
	form.Set("hidden", true)
	add.Set("hidden", false)
	add.Call("focus")
}
