package tm2ResponseView

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"client1/v2/app/api"
	"client1/v2/app/appCore"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
)

const Resource = "tm2EventResponses"
const path = "/tm2/event-responses"

type event struct {
	ID               int64     `json:"id"`
	Name             string    `json:"name"`
	RetainUntil      time.Time `json:"retain_until"`
	DisputeOpen      bool      `json:"dispute_open"`
	CanManageDispute bool      `json:"can_manage_dispute"`
}

type response struct {
	Name      string                     `json:"display_name"`
	Questions []api.Question             `json:"questions"`
	Answers   map[string]json.RawMessage `json:"answers"`
}

type View struct {
	doc, root, list js.Value
	app             *appCore.AppCore
	load, save      httpProcessor.LoadScope
	panels          []*httpProcessor.LoadScope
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

func (v *View) closePanels() {
	for _, panel := range v.panels {
		panel.Cancel()
	}
	v.panels = nil
}

func (v *View) ResetView() {
	v.load.Cancel()
	v.save.Cancel()
	v.closePanels()
	viewHelpers.CancelDialogs(v.root)
	v.root.Set("textContent", "")
	v.page = httpProcessor.Page{}
}

func (v *View) FetchItems() {
	v.ResetView()
	v.list = v.doc.Call("createElement", "div")
	v.root.Call("appendChild", v.list)
	v.fetchPage()
}

func (v *View) fetchPage() {
	v.closePanels()
	page := v.page.Snapshot()
	ticket := v.load.Start()
	v.list.Set("textContent", "Loading events…")
	go func() {
		var items []event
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
		viewHelpers.PageControls(v.list, &v.page, len(items), v.fetchPage)
	}()
}

func eventURL(id int64) string { return path + "/" + strconv.FormatInt(id, 10) }

func (v *View) renderEvent(item event) {
	row := v.doc.Call("createElement", "div")
	summary := item.Name + " · Retained until " + item.RetainUntil.Local().Format("2 Jan 2006")
	if item.DisputeOpen {
		summary = item.Name + " · Retention paused for dispute"
	}
	row.Set("textContent", summary)
	if item.CanManageDispute && v.app.HasAccess(Resource, []string{http.MethodPut}, []string{"own", "any"}) {
		caption, prompt := "Open dispute", "Keep the questionnaire responses while the dispute is open?"
		if item.DisputeOpen {
			caption, prompt = "Close dispute", "Resume the event retention period? Responses past their expiry date can be removed."
		}
		button := viewHelpers.Button(func(button js.Value, _ []js.Value) any {
			go func() {
				if viewHelpers.Confirm(v.root, prompt) && button.Get("isConnected").Bool() {
					v.changeDispute(item, button)
				}
			}()
			return nil
		}, v.doc, caption, "")
		viewHelpers.Action(button, http.MethodPut)
		row.Call("appendChild", button)
	}
	panel := v.doc.Call("createElement", "div")
	scope := &httpProcessor.LoadScope{}
	v.panels = append(v.panels, scope)
	viewHelpers.LayoutDisclosureRecord(row, panel, "tm2-responses-"+strconv.FormatInt(item.ID, 10), func(open bool) {
		if open {
			v.fetchResponses(panel, scope, item.ID, 0)
		} else {
			scope.Cancel()
			panel.Set("textContent", "")
		}
	})
	v.list.Call("appendChild", row)
}

func (v *View) changeDispute(item event, button js.Value) {
	ticket := v.save.Start()
	button.Set("disabled", true)
	input := map[string]bool{"open": !item.DisputeOpen}
	err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPut, eventURL(item.ID)+"/dispute", nil, &input)
	if !ticket.Finish(err) {
		return
	}
	button.Set("disabled", false)
	if err != nil {
		viewHelpers.Feedback(v.root, "Could not save the dispute status. Please retry.")
		return
	}
	viewHelpers.Feedback(v.root, "Dispute status saved.")
	v.fetchPage()
}

func (v *View) fetchResponses(panel js.Value, scope *httpProcessor.LoadScope, eventID, after int64) {
	ticket := scope.Start()
	panel.Set("textContent", "Loading questionnaire responses…")
	go func() {
		var result struct {
			Items []response `json:"items"`
			Next  int64      `json:"next"`
		}
		url := eventURL(eventID) + "?after=" + strconv.FormatInt(after, 10)
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, url, &result, nil)
		if !ticket.Finish(err) {
			return
		}
		panel.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(panel, func() { v.fetchResponses(panel, scope, eventID, after) })
			return
		}
		for _, item := range result.Items {
			card := v.doc.Call("createElement", "section")
			heading := v.doc.Call("createElement", "h3")
			heading.Set("textContent", item.Name)
			card.Call("appendChild", heading)
			fields := make([]viewHelpers.RecordField, 0, len(item.Questions))
			for _, question := range item.Questions {
				fields = append(fields, viewHelpers.RecordField{Label: question.Label, Value: formatAnswer(item.Answers[question.Key])})
			}
			viewHelpers.AdminRecordFields(card, fields...)
			panel.Call("appendChild", card)
		}
		viewHelpers.EmptyState(panel, len(result.Items))
		if result.Next > 0 {
			panel.Call("appendChild", viewHelpers.Button(func(js.Value, []js.Value) any {
				v.fetchResponses(panel, scope, eventID, result.Next)
				return nil
			}, v.doc, "Next responses", ""))
		}
		if after > 0 {
			panel.Call("appendChild", viewHelpers.Button(func(js.Value, []js.Value) any {
				v.fetchResponses(panel, scope, eventID, 0)
				return nil
			}, v.doc, "First responses", ""))
		}
	}()
}

func formatAnswer(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "No answer"
	}
	var value any
	if json.Unmarshal(raw, &value) == nil {
		switch answer := value.(type) {
		case string:
			return answer
		case bool:
			if answer {
				return "Yes"
			}
			return "No"
		case []any:
			items := make([]string, 0, len(answer))
			for _, item := range answer {
				if text, ok := item.(string); ok {
					items = append(items, text)
				}
			}
			return strings.Join(items, ", ")
		}
	}
	return "No answer"
}
