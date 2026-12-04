package tm2BookingView

import (
	"fmt"
	"net/http"
	"strconv"
	"syscall/js"

	"client1/v2/app/api"
	"client1/v2/app/appCore"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
)

const Resource = "tm2Bookings"
const path = "/tm2/bookings"

type View struct {
	doc, root, list, form js.Value
	app                   *appCore.AppCore
	load, lookup, save    httpProcessor.LoadScope
	page                  httpProcessor.Page
	editor                viewHelpers.RowEditor
	closeEvent            func()
	details               []*httpProcessor.LoadScope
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
	v.lookup.Cancel()
	v.save.Cancel()
	v.stopEventEditor()
	v.closeDetails()
	viewHelpers.CancelDialogs(v.root)
	v.root.Set("textContent", "")
	v.page = httpProcessor.Page{}
}

func (v *View) FetchItems() {
	v.ResetView()
	v.form = v.doc.Call("createElement", "div")
	v.list = v.doc.Call("createElement", "div")
	if v.canWrite() {
		event := viewHelpers.Button(func(trigger js.Value, _ []js.Value) any {
			if v.editor.Open(js.Undefined(), trigger) {
				v.stopEventEditor()
				v.showEvents(httpProcessor.Page{})
			}
			return nil
		}, v.doc, "Book an event", "")
		viewHelpers.Action(event, http.MethodPost)
		viewHelpers.StyleButtonPrimary(event)
		v.root.Call("appendChild", event)
		book := viewHelpers.Button(func(trigger js.Value, _ []js.Value) any {
			if v.editor.Open(js.Undefined(), trigger) {
				v.stopEventEditor()
				v.lookup.Cancel()
				v.renderDirect()
			}
			return nil
		}, v.doc, "Book a product", "")
		viewHelpers.Action(book, http.MethodPost)
		viewHelpers.StyleButtonPrimary(book)
		v.root.Call("appendChild", book)
	}
	v.editor.Mount(v.root, v.form)
	v.root.Call("appendChild", v.list)
	v.fetchPage()
}

func (v *View) canWrite() bool {
	return v.app.HasAccess(Resource, []string{http.MethodPost}, []string{"own", "any"})
}

func (v *View) fetchPage() {
	v.closeDetails()
	v.editor.CloseIfInline()
	page := v.page.Snapshot()
	ticket := v.load.Start()
	v.list.Set("textContent", "Loading your bookings…")
	go func() {
		var bookings []api.TM2Booking
		err := v.app.HttpClient.PageRequestContext(ticket.Context, &page, http.MethodGet, path, &bookings, nil)
		if !ticket.Finish(err) {
			return
		}
		v.page = page
		v.list.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.list, v.fetchPage)
			return
		}
		for _, booking := range bookings {
			v.renderBooking(booking)
		}
		viewHelpers.EmptyState(v.list, len(bookings))
		previous := v.page.Snapshot()
		viewHelpers.PageControls(v.list, &v.page, len(bookings), func() {
			if v.form.Call("querySelector", "form[aria-busy=true]").Truthy() ||
				(v.form.Call("querySelector", "form[data-admin-dirty]").Truthy() &&
					!js.Global().Call("confirm", "Discard unsaved booking details?").Bool()) {
				v.page = previous
				return
			}
			v.lookup.Cancel()
			v.stopEventEditor()
			v.editor.Close(false)
			v.fetchPage()
		})
	}()
}

func bookingPath(id int64) string { return path + "/" + strconv.FormatInt(id, 10) }

func price(amount int64, currency string) string {
	if currency == "NZD" {
		currency = "NZ$"
	}
	return fmt.Sprintf("%s%d.%02d", currency, amount/100, amount%100)
}

func (v *View) renderBooking(booking api.TM2Booking) {
	row := v.doc.Call("createElement", "div")
	row.Set("textContent", fmt.Sprintf("%s · %s to %s · %s · %s",
		booking.Title, booking.StartDate, booking.EndDate, bookingStatus(booking.State), price(booking.AmountMinor, booking.Currency)))
	if v.canWrite() && (booking.State == "draft" || booking.State == "held") {
		pay := viewHelpers.Button(func(trigger js.Value, _ []js.Value) any {
			if v.editor.Open(row, trigger) {
				v.stopEventEditor()
				v.lookup.Cancel()
				v.renderPayment(booking)
			}
			return nil
		}, v.doc, "Review and pay", "")
		viewHelpers.Action(pay, http.MethodPost)
		row.Call("appendChild", pay)
	}
	if booking.EventID != nil && (booking.State == "confirmed" || booking.State == "cancelled") {
		v.addParticipantDisclosure(row, booking)
	} else {
		viewHelpers.LayoutAdminRecord(row)
	}
	v.list.Call("appendChild", row)
}

func bookingStatus(state string) string {
	switch state {
	case "draft":
		return "Draft"
	case "held":
		return "Payment pending"
	case "confirmed":
		return "Confirmed"
	case "cancelled":
		return "Cancelled"
	default:
		return state
	}
}

func (v *View) renderPayment(booking api.TM2Booking) {
	var form js.Value
	form = viewHelpers.Form(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		if form.Call("getAttribute", "aria-busy").String() != "true" {
			v.startPayment(form, booking)
		}
		return nil
	}, v.doc, "tm2-booking-payment")
	review := v.doc.Call("createElement", "p")
	review.Set("textContent", fmt.Sprintf("%s from %s to %s. Total %s.",
		booking.Title, booking.StartDate, booking.EndDate, price(booking.AmountMinor, booking.Currency)))
	caption := "Continue to payment"
	if booking.AmountMinor == 0 {
		caption = "Confirm booking"
	}
	pay := viewHelpers.SubmitButton(v.doc, caption, "")
	viewHelpers.StyleButtonPrimary(pay)
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		v.editor.Close(true)
		return nil
	}, v.doc, "Back", "")
	form.Call("append", review, viewHelpers.FormButtonRow(v.doc, pay, cancel))
	v.form.Call("appendChild", form)
	v.editor.Focus()
}

func (v *View) startPayment(form js.Value, booking api.TM2Booking) {
	viewHelpers.Pending(form, true)
	ticket := v.save.Start()
	go func() {
		var result struct {
			State string `json:"state"`
			URL   string `json:"checkout_url"`
		}
		payload := map[string]any{"amount_minor": booking.AmountMinor, "currency": booking.Currency}
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, bookingPath(booking.ID)+"/checkout", &result, &payload)
		if !ticket.Finish(err) {
			return
		}
		viewHelpers.Pending(form, false)
		if err != nil {
			v.showError(err, "Payment could not be started. Please retry.")
			return
		}
		if result.URL != "" {
			js.Global().Get("location").Call("assign", result.URL)
			return
		}
		v.editor.Close(false)
		viewHelpers.Feedback(v.root, "Booking confirmed.")
		v.fetchPage()
	}()
}

func (v *View) showError(err error, message string) {
	if typed := httpProcessor.FindAPIError(err); typed != nil {
		message = typed.Message
	}
	viewHelpers.Feedback(v.form, message)
}
