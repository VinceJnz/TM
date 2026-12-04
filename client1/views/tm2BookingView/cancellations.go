package tm2BookingView

import (
	"fmt"
	"net/http"
	"strconv"
	"syscall/js"

	"client1/v2/app/api"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
)

func participantURL(booking, participant int64) string {
	return bookingPath(booking) + "/participants/" + strconv.FormatInt(participant, 10)
}

func (v *View) closeDetails() {
	for _, scope := range v.details {
		scope.Cancel()
	}
	v.details = nil
}

func (v *View) addParticipantDisclosure(row js.Value, booking api.TM2Booking) {
	panel := v.doc.Call("createElement", "div")
	scope := &httpProcessor.LoadScope{}
	v.details = append(v.details, scope)
	viewHelpers.LayoutDisclosureRecord(row, panel, "tm2-booking-"+strconv.FormatInt(booking.ID, 10)+"-people", func(open bool) {
		if open {
			v.fetchParticipants(panel, scope, booking.ID)
		} else {
			scope.Cancel()
		}
	})
}

func (v *View) fetchParticipants(panel js.Value, scope *httpProcessor.LoadScope, booking int64) {
	ticket := scope.Start()
	panel.Set("textContent", "Loading participants…")
	go func() {
		var items []api.TM2CancellationDetails
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, bookingPath(booking)+"/participants", &items, nil)
		if !ticket.Finish(err) {
			return
		}
		panel.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(panel, func() { v.fetchParticipants(panel, scope, booking) })
			return
		}
		for _, item := range items {
			row := v.doc.Call("createElement", "div")
			row.Set("textContent", fmt.Sprintf("%s · %s to %s · %s", item.DisplayName, item.StartDate, item.EndDate,
				price(item.PaidMinor, item.Currency)))
			if item.CancelledAt != nil {
				row.Call("append", " · Cancelled · Fee retained "+price(item.Penalty, item.Currency))
				if item.RefundMinor > 0 {
					row.Call("append", " · "+refundDescription(item.RefundState)+" "+price(item.RefundMinor, item.Currency))
				}
			} else if v.canWrite() {
				cancel := viewHelpers.Button(func(button js.Value, _ []js.Value) any {
					go v.cancelParticipant(panel, button, scope, booking, item)
					return nil
				}, v.doc, "Cancel participant", "")
				viewHelpers.Action(cancel, http.MethodPost)
				row.Call("appendChild", cancel)
			}
			viewHelpers.LayoutAdminRecord(row)
			panel.Call("appendChild", row)
		}
		viewHelpers.EmptyState(panel, len(items))
	}()
}

func refundDescription(state string) string {
	switch state {
	case "succeeded":
		return "Refunded"
	case "failed":
		return "Refund needs attention"
	default:
		return "Refund pending"
	}
}

func (v *View) cancelParticipant(panel, button js.Value, scope *httpProcessor.LoadScope, booking int64, item api.TM2CancellationDetails) {
	message := fmt.Sprintf("Cancel the booking for %s? The cancellation fee is %s. The refund is %s.",
		item.DisplayName, price(item.Penalty, item.Currency), price(item.PaidMinor-item.Penalty, item.Currency))
	if !viewHelpers.Confirm(v.root, message) || !button.Get("isConnected").Bool() {
		return
	}
	viewHelpers.Pending(panel, true)
	ticket := v.save.Start()
	input := map[string]int64{"expected_penalty_minor": item.Penalty}
	err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, participantURL(booking, item.ID)+"/cancel", nil, &input)
	if !ticket.Finish(err) {
		return
	}
	viewHelpers.Pending(panel, false)
	if err != nil {
		message := "Could not cancel the participant. Please retry."
		if typed := httpProcessor.FindAPIError(err); typed != nil {
			message = typed.Message
			if typed.Code == "penalty_changed" {
				v.fetchParticipants(panel, scope, booking)
				viewHelpers.Feedback(v.root, message)
				return
			}
		}
		viewHelpers.Feedback(panel, message)
		return
	}
	viewHelpers.Feedback(v.root, "Participant cancelled.")
	v.fetchPage()
}
