package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall/js"
)

const MemberResource = "/bookingV2"
const OrganiserResource = "/bookingV2Organiser"

type trip struct {
	HasInventory           bool   `json:"has_inventory"`
	MinimumPrice           *int64 `json:"minimum_price_minor,omitempty"`
	MaximumPrice           *int64 `json:"maximum_price_minor,omitempty"`
	Published              bool   `json:"published"`
	Version                int    `json:"version"`
	LeaderID               int    `json:"leader_id"`
	Capacity               *int   `json:"max_participants"`
	HasVariants            bool   `json:"has_entry_variants"`
	BookingKind            string `json:"booking_kind,omitempty"`
	PaidEntry              bool   `json:"paid_entry"`
	LeaderApproval         bool   `json:"leader_approval"`
	ID                     int    `json:"id"`
	Title                  string `json:"title"`
	Date                   string `json:"date"`
	EndDate                string `json:"end_date"`
	Leader                 string `json:"leader"`
	Requirements           string `json:"requirements"`
	Joined                 bool   `json:"joined"`
	Attending              bool   `json:"attending"`
	RequireAcknowledgement bool   `json:"require_acknowledgement"`
}

type View struct {
	doc, root, list, status js.Value
	tripList                js.Value
	app                     *appCore.AppCore
	organiser               bool
	inventory               bool
	reservations            bool
	vouchers                bool
	finance                 bool
	membership              bool
	membershipAdmin         bool
	pricing                 bool
	rowEditor               viewHelpers.RowEditor
	editHost                js.Value
	showBookingCategory     func(string)
	bookingContext          context.Context
	setMembershipPeople     func([]memberChoice)
	cancel                  context.CancelFunc
}

func New(doc js.Value, app *appCore.AppCore, organiser bool) *View {
	root := doc.Call("createElement", "section")
	root.Set("className", "tm-parallel-booking")
	root.Set("hidden", true)
	return &View{doc: doc, root: root, app: app, organiser: organiser}
}
func (v *View) GetDiv() js.Value { return v.root }
func (v *View) Display()         { v.root.Set("hidden", false) }
func (v *View) Hide()            { v.root.Set("hidden", true); v.ResetView() }
func (v *View) ResetView() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	viewHelpers.CancelDialogs(v.root)
	v.root.Set("inert", false)
	v.root.Set("textContent", "")
	v.rowEditor = viewHelpers.RowEditor{}
	v.editHost = js.Undefined()
	v.setMembershipPeople = nil
	v.showBookingCategory = nil
	v.bookingContext = nil
	v.tripList = js.Undefined()
}

func (v *View) element(parent js.Value, tag, text string) js.Value {
	node := v.doc.Call("createElement", tag)
	if tag == "button" {
		viewHelpers.StyleButtonSecondary(node)
	}
	node.Set("textContent", text)
	parent.Call("appendChild", node)
	return node
}

func (v *View) button(parent js.Value, text string, action func(js.Value)) js.Value {
	button := v.element(parent, "button", text)
	button.Set("type", "button")
	domEvents.Listen(button, "click", func(_ js.Value, _ []js.Value) any {
		action(button)
		return nil
	})
	return button
}

func (v *View) FetchItems() {
	v.ResetView()
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.status = v.element(v.root, "p", "Loading...")
	v.status.Set("className", "tm-feedback tm-parallel-status")
	v.status.Call("setAttribute", "role", "status")
	if v.pricing {
		v.pricingPage(ctx)
		return
	}
	if v.membershipAdmin {
		v.membershipAdminPage(ctx)
		return
	}
	if v.membership {
		v.membershipPage(ctx)
		return
	}
	if v.finance {
		v.financePage(ctx)
		return
	}
	if v.vouchers {
		v.vouchersPage(ctx)
		return
	}
	if v.reservations {
		v.reservationsPage(ctx)
		return
	}
	if v.inventory {
		v.inventoryPage(ctx)
		return
	}
	if v.organiser {
		tools := v.element(v.root, "div", "")
		tools.Set("className", "tm-booking-actions")
		if v.app.HasAccess("bookingV2Organiser", []string{http.MethodPost}, []string{"any"}) {
			add := v.button(tools, "Add trip", func(button js.Value) {
				if v.rowEditor.Toggle(js.Undefined(), button) {
					v.tripDetailsForm(ctx, trip{})
				}
			})
			viewHelpers.StyleButtonPrimary(add)
		}
		v.editHost = v.doc.Call("createElement", "div")
		v.rowEditor.Mount(v.root, v.editHost)
	}
	v.list = v.element(v.root, "div", "")
	v.load(ctx)
}

func (v *View) load(ctx context.Context) {
	path := "/booking-v2/trips"
	if v.organiser {
		path = "/booking-v2/organiser"
	}
	list := v.list
	if v.tripList.Truthy() {
		list = v.tripList
	}
	go func() {
		var trips []trip
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, path, &trips, nil)
		if ctx.Err() != nil {
			return
		}
		v.status.Set("textContent", "")
		list.Set("textContent", "")
		if err != nil {
			v.status.Set("textContent", "Could not load trips.")
			v.button(list, "Retry", func(button js.Value) { button.Set("disabled", true); v.load(ctx) })
			return
		}
		if len(trips) == 0 {
			list.Set("textContent", "No trips to show.")
		}
		for _, item := range trips {
			if v.organiser {
				v.renderOrganiserTrip(ctx, list, item)
			} else {
				v.renderTrip(ctx, list, item)
			}
		}
	}()
}

func (v *View) renderTrip(ctx context.Context, list js.Value, item trip) {
	row := v.element(list, "article", "")
	row.Set("className", "tm-card tm-booking-card")
	summary := v.element(row, "div", "")
	summary.Set("className", "tm-booking-summary")
	v.element(summary, "h3", item.Title).Set("className", "tm-booking-title")
	v.element(summary, "span", tripCardPrice(item)).Set("className", "tm-booking-cost")
	dates := item.Date
	if item.EndDate != "" && item.EndDate != item.Date {
		dates += " to " + item.EndDate
	}
	v.element(row, "p", dates+" · Led by "+item.Leader).Set("className", "tm-trip-meta")
	if item.Requirements != "" {
		requirement := v.element(row, "p", item.Requirements)
		requirement.Set("className", "tm-booking-notes")
	}
	id := strconv.Itoa(item.ID)
	if item.HasInventory && v.reservationAccess(http.MethodGet) {
		inventory := v.inventoryDisclosure(row, "Trip inventory", func(panel js.Value) { v.tripInventorySelection(ctx, panel, item) })
		if item.Joined && len(v.tripSelections(item.ID)) > 0 {
			inventory.Set("open", true)
		}
	}
	if item.Attending && v.reservationAccess(http.MethodGet) {
		extras := v.element(row, "div", "")
		extras.Set("className", "tm-booking-actions")
		for _, choice := range []struct{ label, kind string }{
			{"Book accommodation for this trip", "lodge"},
			{"Hire equipment for this trip", "equipment"},
		} {
			v.button(extras, choice.label, func(_ js.Value) {
				v.appReservationTrip(item, choice.kind)
				if v.showBookingCategory != nil {
					v.showBookingCategory(choice.kind)
				}
			})
		}
	}
	if item.Attending && !item.Joined {
		v.element(row, "p", "Your place was booked by another member.")
	}
	if !item.Published {
		v.element(row, "p", "Closed to new bookings")
	}
	if item.PaidEntry {
		v.tripEntryMember(ctx, row, item, id)
		return
	}
	method, label := http.MethodPost, "Confirm booking"
	if item.Joined {
		v.element(row, "p", "Confirmed").Set("className", "tm-booking-status")
		method, label = http.MethodDelete, "Cancel booking"
	}
	acknowledged := func() bool { return false }
	if item.Published && v.app.HasAccess("bookingV2", []string{http.MethodPost}, []string{"own", "any"}) {
		if item.RequireAcknowledgement {
			ack := v.element(v.element(row, "label", "I confirm the fitness and gear requirements for the people I am booking "), "input", "")
			ack.Set("type", "checkbox")
			acknowledged = func() bool { return ack.Get("checked").Bool() }
		}
		v.groupBooking(ctx, row, item, acknowledged)
	}
	if (!item.Joined && (item.Attending || !item.Published)) || !v.app.HasAccess("bookingV2", []string{method}, []string{"own", "any"}) {
		return
	}
	actions := v.element(row, "div", "")
	actions.Set("className", "tm-booking-actions")
	button := v.button(actions, label, func(button js.Value) {
		if item.Joined && !js.Global().Call("confirm", "Cancel all the places you booked on this trip?").Bool() {
			return
		}
		button.Set("disabled", true)
		var payload any
		if method == http.MethodPost && item.RequireAcknowledgement {
			if !acknowledged() {
				button.Set("disabled", false)
				v.status.Set("textContent", "Confirm the trip requirements first.")
				return
			}
			payload = struct {
				Acknowledged bool `json:"requirements_acknowledged"`
			}{true}
		}
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, method, "/booking-v2/trips/"+id+"/attendance", nil, payload)
			if ctx.Err() != nil {
				return
			}
			button.Set("disabled", false)
			if err != nil {
				v.status.Set("textContent", "Could not change booking. The trip may have ended.")
				return
			}
			v.load(ctx)
		}()
	})
	if method == http.MethodPost {
		viewHelpers.StyleButtonPrimary(button)
	}
}

func tripCardPrice(item trip) string {
	if !item.PaidEntry {
		return "Free"
	}
	if item.MinimumPrice == nil || item.MaximumPrice == nil {
		return "Price pending"
	}
	if *item.MinimumPrice != *item.MaximumPrice {
		if *item.MinimumPrice == 0 {
			return "Free to " + bookingMoney(*item.MaximumPrice) + " per person"
		}
		return "From " + bookingMoney(*item.MinimumPrice) + " per person"
	}
	return tripRateLabel(*item.MinimumPrice)
}

func (v *View) groupBooking(ctx context.Context, row js.Value, trip trip, acknowledged func() bool) {
	id := strconv.Itoa(trip.ID)
	details := v.element(row, "details", "")
	v.disclosureHeading(details, "Book for other people")
	input := v.element(v.element(details, "label", "Search by participant name "), "input", "")
	input.Set("type", "search")
	input.Set("maxLength", 100)
	results := v.element(details, "div", "")
	selections := v.element(details, "div", "")
	selected := v.inventoryParticipants(trip.ID)
	if len(selected) > 0 {
		details.Set("open", true)
	}
	var renderSelections func()
	renderSelections = func() {
		selections.Set("textContent", "")
		for _, p := range selected {
			p := p
			v.button(selections, "Remove "+p.Name, func(_ js.Value) {
				for index, current := range selected {
					if current.ID == p.ID {
						selected = append(selected[:index], selected[index+1:]...)
						break
					}
				}
				renderSelections()
			})
		}
		if len(selected) == 0 {
			return
		}
		v.button(selections, "Confirm selected participants", func(button js.Value) {
			button.Set("disabled", true)
			ids := make([]int, len(selected))
			for index, p := range selected {
				ids[index] = p.ID
			}
			payload := struct {
				IDs          []int `json:"participant_ids"`
				Acknowledged bool  `json:"requirements_acknowledged"`
			}{IDs: ids, Acknowledged: acknowledged()}
			go func() {
				err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, "/booking-v2/trips/"+id+"/attendance", nil, payload)
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					button.Set("disabled", false)
					v.status.Set("textContent", "Could not book the selected participants. Check whether they already have places.")
					return
				}
				v.load(ctx)
			}()
		})
	}
	if trip.HasInventory {
		v.button(details, "Use inventory participants", func(_ js.Value) {
			selected = v.inventoryParticipants(trip.ID)
			renderSelections()
		})
	}
	renderSelections()
	v.button(details, "Find people", func(button js.Value) {
		term := strings.TrimSpace(input.Get("value").String())
		if len([]rune(term)) < 2 {
			results.Set("textContent", "Enter at least two characters.")
			return
		}
		button.Set("disabled", true)
		results.Set("textContent", "Searching...")
		go func() {
			var people []memberChoice
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, "/booking-v2/trips/"+id+"/people?q="+url.QueryEscape(term), &people, nil)
			if ctx.Err() != nil {
				return
			}
			button.Set("disabled", false)
			if err != nil {
				results.Set("textContent", "Could not search. Try again.")
				return
			}
			results.Set("textContent", "")
			if len(people) == 0 {
				results.Set("textContent", "No matching people.")
			}
			for _, p := range people {
				p := p
				v.button(results, "Add "+p.Name, func(_ js.Value) {
					if len(selected) >= 25 {
						v.status.Set("textContent", "Choose up to 25 people.")
						return
					}
					for _, current := range selected {
						if current.ID == p.ID {
							return
						}
					}
					selected = append(selected, p)
					renderSelections()
				})
			}
		}()
	})
}
