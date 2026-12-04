package tm2MembershipView

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"syscall/js"

	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
	"github.com/shopspring/decimal"
)

const ManualResource = "tm2ManualMembershipPayments"
const manualPath = "/tm2/manual-membership-payments"

type manualPayment struct {
	ID          int64   `json:"id"`
	CycleID     int64   `json:"cycle_id"`
	MemberName  string  `json:"member_name"`
	ProductName string  `json:"product_name"`
	AmountMinor int64   `json:"amount_minor"`
	StartsOn    string  `json:"starts_on"`
	EndsOn      string  `json:"ends_on"`
	ReceivedOn  *string `json:"received_on"`
}

func (p manualPayment) reference() string { return "TM2-M-" + strconv.FormatInt(p.ID, 10) }

func (p manualPayment) amount() string { return fmt.Sprintf("NZ$0.%02d", p.AmountMinor) }

type ManualView struct {
	doc, root, list, form js.Value
	app                   *appCore.AppCore
	load, save            httpProcessor.LoadScope
	page                  httpProcessor.Page
	editor                viewHelpers.RowEditor
}

func NewManual(doc js.Value, app *appCore.AppCore) *ManualView {
	return &ManualView{doc: doc, app: app, root: doc.Call("createElement", "section")}
}

func (v *ManualView) GetDiv() js.Value { return v.root }
func (v *ManualView) Display()         { v.root.Set("hidden", false) }
func (v *ManualView) Hide() {
	v.root.Set("hidden", true)
	v.ResetView()
}

func (v *ManualView) ResetView() {
	v.load.Cancel()
	v.save.Cancel()
	viewHelpers.CancelDialogs(v.root)
	v.root.Set("textContent", "")
	v.page = httpProcessor.Page{}
}

func (v *ManualView) FetchItems() {
	v.ResetView()
	v.form = v.doc.Call("createElement", "div")
	v.list = v.doc.Call("createElement", "div")
	v.editor.Mount(v.root, v.form)
	v.root.Call("appendChild", v.list)
	v.fetchPage()
}

func (v *ManualView) fetchPage() {
	v.editor.CloseIfInline()
	page := v.page.Snapshot()
	ticket := v.load.Start()
	v.list.Set("textContent", "Loading manual membership payments…")
	go func() {
		var items []manualPayment
		err := v.app.HttpClient.PageRequestContext(ticket.Context, &page, http.MethodGet, manualPath, &items, nil)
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
			v.renderPayment(item)
		}
		viewHelpers.EmptyState(v.list, len(items))
		previous := v.page.Snapshot()
		viewHelpers.PageControls(v.list, &v.page, len(items), func() {
			if v.form.Call("querySelector", "form[aria-busy=true]").Truthy() ||
				(v.form.Call("querySelector", "form[data-admin-dirty]").Truthy() &&
					!js.Global().Call("confirm", "Discard the unsaved payment details?").Bool()) {
				v.page = previous
				return
			}
			v.fetchPage()
		})
	}()
}

func (v *ManualView) renderPayment(item manualPayment) {
	row := v.doc.Call("createElement", "div")
	status := "Awaiting payment"
	if item.ReceivedOn != nil {
		status = "Received " + *item.ReceivedOn
	}
	row.Set("textContent", strings.Join([]string{item.reference(), item.MemberName, item.ProductName, item.amount(), status}, " · "))
	if item.ReceivedOn == nil && v.app.HasAccess(ManualResource, []string{http.MethodPost}, []string{"any"}) {
		button := viewHelpers.Button(func(button js.Value, _ []js.Value) any {
			if v.editor.Open(row, button) {
				v.recordPayment(item)
			}
			return nil
		}, v.doc, "Record payment received", "")
		viewHelpers.Action(button, http.MethodPost)
		row.Call("appendChild", button)
	}
	viewHelpers.LayoutAdminRecord(row)
	v.list.Call("appendChild", row)
}

func (v *ManualView) recordPayment(item manualPayment) {
	amountGroup, amount := viewHelpers.StringEdit("", v.doc, "Received amount (NZD)", "number", "tm2-manual-amount")
	amount.Set("min", "0.01")
	amount.Set("max", "0.49")
	amount.Set("step", "0.01")
	dateGroup, date := viewHelpers.StringEdit("", v.doc, "Received date (New Zealand)", "date", "tm2-manual-received")
	date.Set("min", item.StartsOn)
	date.Set("max", item.EndsOn)
	referenceGroup, reference := viewHelpers.StringEdit("", v.doc, "Deposit reference", "text", "tm2-manual-deposit-reference")
	reference.Set("maxLength", 200)
	for _, field := range []js.Value{amount, date, reference} {
		field.Set("required", true)
	}
	var form js.Value
	form = viewHelpers.Form(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		if form.Call("getAttribute", "aria-busy").String() == "true" {
			return nil
		}
		received, err := decimal.NewFromString(amount.Get("value").String())
		deposit := strings.TrimSpace(reference.Get("value").String())
		if err != nil || !received.Shift(2).Equal(decimal.NewFromInt(item.AmountMinor)) || deposit == "" {
			viewHelpers.Feedback(form, "Enter the exact received amount and the deposit reference.")
			return nil
		}
		v.savePayment(form, item, date.Get("value").String(), deposit)
		return nil
	}, v.doc, "tm2-manual-payment")
	domEvents.Listen(form, "input", func(js.Value, []js.Value) any {
		form.Call("setAttribute", "data-admin-dirty", "")
		return nil
	})
	submit := viewHelpers.SubmitButton(v.doc, "Confirm payment received", "")
	viewHelpers.StyleButtonPrimary(submit)
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		go func() {
			if (!form.Call("hasAttribute", "data-admin-dirty").Bool() ||
				viewHelpers.Confirm(v.root, "Discard the unsaved payment details?")) && form.Get("isConnected").Bool() {
				v.editor.Close(true)
			}
		}()
		return nil
	}, v.doc, "Cancel", "")
	form.Call("append", amountGroup, dateGroup, referenceGroup, viewHelpers.FormButtonRow(v.doc, submit, cancel))
	v.form.Call("appendChild", form)
	v.editor.Focus()
}

func (v *ManualView) savePayment(form js.Value, item manualPayment, receivedOn, reference string) {
	viewHelpers.Pending(form, true)
	ticket := v.save.Start()
	go func() {
		input := map[string]any{"amount_minor": item.AmountMinor, "received_on": receivedOn, "deposit_reference": reference}
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, manualPath+"/"+strconv.FormatInt(item.ID, 10), nil, &input)
		if !ticket.Finish(err) {
			return
		}
		viewHelpers.Pending(form, false)
		if err != nil {
			message := "Could not record the payment. Please retry."
			if typed := httpProcessor.FindAPIError(err); typed != nil {
				message = typed.Message
			}
			viewHelpers.Feedback(form, message)
			return
		}
		v.editor.Close(false)
		viewHelpers.Feedback(v.root, "Payment recorded and membership confirmed.")
		v.fetchPage()
	}()
}
