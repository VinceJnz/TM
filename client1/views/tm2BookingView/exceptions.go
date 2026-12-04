package tm2BookingView

import (
	"fmt"
	"net/http"
	"strings"
	"syscall/js"

	"client1/v2/app/api"
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
	"github.com/shopspring/decimal"
)

const ExceptionResource = "tm2CancellationExceptions"
const exceptionPath = "/tm2/cancellation-exceptions"

type ExceptionView struct {
	doc, root, list, form js.Value
	app                   *appCore.AppCore
	load, save            httpProcessor.LoadScope
	page                  httpProcessor.Page
	editor                viewHelpers.RowEditor
}

func NewExceptions(doc js.Value, app *appCore.AppCore) *ExceptionView {
	return &ExceptionView{doc: doc, app: app, root: doc.Call("createElement", "section")}
}

func (v *ExceptionView) GetDiv() js.Value { return v.root }
func (v *ExceptionView) Display()         { v.root.Set("hidden", false) }
func (v *ExceptionView) Hide() {
	v.root.Set("hidden", true)
	v.ResetView()
}

func (v *ExceptionView) ResetView() {
	v.load.Cancel()
	v.save.Cancel()
	viewHelpers.CancelDialogs(v.root)
	v.root.Set("textContent", "")
	v.page = httpProcessor.Page{}
}

func (v *ExceptionView) FetchItems() {
	v.ResetView()
	v.form = v.doc.Call("createElement", "div")
	v.list = v.doc.Call("createElement", "div")
	v.editor.Mount(v.root, v.form)
	v.root.Call("appendChild", v.list)
	v.fetchPage()
}

func (v *ExceptionView) fetchPage() {
	v.editor.CloseIfInline()
	ticket := v.load.Start()
	page := v.page.Snapshot()
	v.list.Set("textContent", "Loading participants…")
	go func() {
		var items []api.TM2CancellationCandidate
		err := v.app.HttpClient.PageRequestContext(ticket.Context, &page, http.MethodGet, exceptionPath, &items, nil)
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
			v.renderCandidate(item)
		}
		viewHelpers.EmptyState(v.list, len(items))
		previous := v.page.Snapshot()
		viewHelpers.PageControls(v.list, &v.page, len(items), func() {
			if v.form.Call("querySelector", "form[aria-busy=true]").Truthy() ||
				(v.form.Call("querySelector", "form[data-admin-dirty]").Truthy() &&
					!js.Global().Call("confirm", "Discard the unsaved cancellation exception?").Bool()) {
				v.page = previous
				return
			}
			v.fetchPage()
		})
	}()
}

func (v *ExceptionView) renderCandidate(item api.TM2CancellationCandidate) {
	row := v.doc.Call("createElement", "div")
	row.Set("textContent", fmt.Sprintf("%s · %s · Cancellation fee %s",
		item.EventName, item.DisplayName, price(item.Penalty, item.Currency)))
	if item.ExceptionApplied {
		row.Call("append", " · Exception approved")
	} else if v.app.HasAccess(ExceptionResource, []string{http.MethodPost}, []string{"own", "any"}) {
		action := viewHelpers.Button(func(button js.Value, _ []js.Value) any {
			if v.editor.Open(row, button) {
				v.renderException(item)
			}
			return nil
		}, v.doc, "Record agreed exception", "")
		viewHelpers.Action(action, http.MethodPost)
		row.Call("appendChild", action)
	}
	viewHelpers.LayoutAdminRecord(row)
	v.list.Call("appendChild", row)
}

func (v *ExceptionView) renderException(item api.TM2CancellationCandidate) {
	amountGroup, amount := viewHelpers.StringEdit("", v.doc, "Agreed cancellation fee ("+item.Currency+")", "number", "tm2-agreed-penalty")
	amount.Set("min", "0")
	amount.Set("max", decimal.NewFromInt(item.Penalty-1).Shift(-2).StringFixed(2))
	amount.Set("step", "0.01")
	amount.Set("required", true)
	label := v.doc.Call("createElement", "label")
	reason := v.doc.Call("createElement", "textarea")
	reason.Set("maxLength", 1000)
	reason.Set("required", true)
	label.Call("append", "Reason for the exception", reason)
	var form js.Value
	form = viewHelpers.Form(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		if form.Call("getAttribute", "aria-busy").String() == "true" {
			return nil
		}
		value, err := decimal.NewFromString(amount.Get("value").String())
		minor := value.Shift(2)
		note := strings.TrimSpace(reason.Get("value").String())
		if err != nil || !minor.IsInteger() || !minor.BigInt().IsInt64() ||
			minor.IsNegative() || minor.IntPart() >= item.Penalty || note == "" {
			viewHelpers.Feedback(form, "Enter a fee below the full cancellation fee and explain the exception.")
			return nil
		}
		agreed := minor.IntPart()
		go func() {
			prompt := fmt.Sprintf("Record the agreed fee of %s and refund %s to the original payer?",
				price(agreed, item.Currency), price(item.PaidMinor-agreed, item.Currency))
			if viewHelpers.Confirm(v.root, prompt) && form.Get("isConnected").Bool() {
				v.saveException(form, item, agreed, note)
			}
		}()
		return nil
	}, v.doc, "tm2-cancellation-exception")
	domEvents.Listen(form, "input", func(js.Value, []js.Value) any {
		form.Call("setAttribute", "data-admin-dirty", "")
		return nil
	})
	submit := viewHelpers.SubmitButton(v.doc, "Record exception", "")
	viewHelpers.StyleButtonPrimary(submit)
	back := viewHelpers.Button(func(js.Value, []js.Value) any {
		go func() {
			if (!form.Call("hasAttribute", "data-admin-dirty").Bool() ||
				viewHelpers.Confirm(v.root, "Discard the unsaved cancellation exception?")) && form.Get("isConnected").Bool() {
				v.editor.Close(true)
			}
		}()
		return nil
	}, v.doc, "Cancel", "")
	form.Call("append", amountGroup, label, viewHelpers.FormButtonRow(v.doc, submit, back))
	v.form.Call("appendChild", form)
	v.editor.Focus()
}

func (v *ExceptionView) saveException(form js.Value, item api.TM2CancellationCandidate, agreed int64, reason string) {
	viewHelpers.Pending(form, true)
	ticket := v.save.Start()
	input := map[string]any{"expected_penalty_minor": item.Penalty, "agreed_penalty_minor": agreed, "reason": reason}
	endpoint := participantURL(item.BookingID, item.ID) + "/exception"
	err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, endpoint, nil, &input)
	if !ticket.Finish(err) {
		return
	}
	viewHelpers.Pending(form, false)
	if err != nil {
		message := "Could not save the exception. Please retry."
		if typed := httpProcessor.FindAPIError(err); typed != nil {
			message = typed.Message
		}
		viewHelpers.Feedback(form, message)
		return
	}
	v.editor.Close(false)
	viewHelpers.Feedback(v.root, "Cancellation exception recorded. Refund pending.")
	v.fetchPage()
}
