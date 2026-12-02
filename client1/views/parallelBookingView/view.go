package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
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
	showBookingCategory     func(string)
	bookingContext          context.Context
	setMembershipPeople     func([]memberChoice)
	cancel                  context.CancelFunc
}

func New(doc js.Value, app *appCore.AppCore, organiser bool) *View {
	root := doc.Call("createElement", "section")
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
	v.root.Set("textContent", "")
	v.setMembershipPeople = nil
	v.showBookingCategory = nil
	v.bookingContext = nil
	v.tripList = js.Undefined()
}

func (v *View) element(parent js.Value, tag, text string) js.Value {
	node := v.doc.Call("createElement", tag)
	node.Set("textContent", text)
	parent.Call("appendChild", node)
	return node
}

func (v *View) button(parent js.Value, text string, action func(js.Value)) {
	button := v.element(parent, "button", text)
	button.Set("type", "button")
	domEvents.Listen(button, "click", func(_ js.Value, _ []js.Value) any {
		action(button)
		return nil
	})
}

func (v *View) FetchItems() {
	v.ResetView()
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.status = v.element(v.root, "p", "Loading trips...")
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
	if v.organiser && v.app.HasAccess("bookingV2Organiser", []string{http.MethodPost}, []string{"any"}) {
		v.createForm(ctx)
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
			v.renderTrip(ctx, list, item)
		}
	}()
}

func (v *View) renderTrip(ctx context.Context, list js.Value, item trip) {
	row := v.element(list, "article", "")
	row.Set("className", "tm-booking-card")
	v.element(row, "h3", item.Title)
	dates := item.Date
	if item.EndDate != "" && item.EndDate != item.Date {
		dates += " to " + item.EndDate
	}
	v.element(row, "p", dates+" - Led by "+item.Leader)
	if item.Requirements != "" {
		requirement := v.element(row, "p", item.Requirements)
		requirement.Get("style").Set("whiteSpace", "pre-wrap")
	}
	id := strconv.Itoa(item.ID)
	if v.organiser {
		if item.PaidEntry {
			v.tripEntryAdmin(ctx, row, id)
		}
		if item.LeaderApproval {
			v.tripApprovalQueue(ctx, row, id)
		}
		roster := v.element(row, "ul", "")
		v.button(row, "Load roster", func(button js.Value) {
			button.Set("disabled", true)
			go func() {
				var names []string
				err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, "/booking-v2/organiser/"+id+"/roster", &names, nil)
				if ctx.Err() != nil {
					return
				}
				button.Set("disabled", false)
				roster.Set("textContent", "")
				if err != nil {
					v.status.Set("textContent", "Could not load roster.")
					return
				}
				v.status.Set("textContent", "")
				if len(names) == 0 {
					v.element(roster, "li", "No confirmed attendees")
				}
				for _, name := range names {
					v.element(roster, "li", name)
				}
			}()
		})
		return
	}
	if item.Attending && v.reservationAccess(http.MethodGet) {
		for _, choice := range []struct{ label, kind string }{
			{"Book accommodation for this trip", "lodge"},
			{"Hire equipment for this trip", "equipment"},
		} {
			v.button(row, choice.label, func(_ js.Value) {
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
	if item.PaidEntry {
		v.tripEntryMember(ctx, row, item, id)
		return
	}
	v.element(row, "p", "Free")
	method, label := http.MethodPost, "Confirm booking"
	if item.Joined {
		v.element(row, "p", "Confirmed")
		method, label = http.MethodDelete, "Cancel booking"
	}
	acknowledged := func() bool { return false }
	if v.app.HasAccess("bookingV2", []string{http.MethodPost}, []string{"own", "any"}) {
		if item.RequireAcknowledgement {
			ack := v.element(v.element(row, "label", "I confirm the fitness and gear requirements for the people I am booking "), "input", "")
			ack.Set("type", "checkbox")
			acknowledged = func() bool { return ack.Get("checked").Bool() }
		}
		v.groupBooking(ctx, row, id, acknowledged)
	}
	if (!item.Joined && item.Attending) || !v.app.HasAccess("bookingV2", []string{method}, []string{"own", "any"}) {
		return
	}
	v.button(row, label, func(button js.Value) {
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
}

func (v *View) createForm(ctx context.Context) {
	form := v.element(v.root, "form", "")
	title := v.element(v.element(form, "label", "Trip title "), "input", "")
	title.Set("required", true)
	title.Set("maxLength", 200)
	date := v.element(v.element(form, "label", "Start date "), "input", "")
	date.Set("type", "date")
	date.Set("required", true)
	end := v.element(v.element(form, "label", "End date "), "input", "")
	end.Set("type", "date")
	end.Set("required", true)
	requirements := v.element(v.element(form, "label", "Fitness and equipment requirements "), "textarea", "")
	requirements.Set("maxLength", 4000)
	capacity := v.element(v.element(form, "label", "Maximum participants (optional) "), "input", "")
	capacity.Set("type", "number")
	capacity.Set("min", 1)
	capacity.Set("max", 10000)
	requireAck := v.element(v.element(form, "label", "Require attendees to confirm the trip requirements "), "input", "")
	requireAck.Set("type", "checkbox")
	paid := v.element(v.element(form, "label", "Require an entry variant "), "input", "")
	paid.Set("type", "checkbox")
	approval := v.element(v.element(form, "label", "Require leader approval before booking "), "input", "")
	approval.Set("type", "checkbox")
	submit := v.element(form, "button", "Publish trip")
	submit.Set("type", "submit")
	v.element(form, "p", "You will be listed as the trip leader.")
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		submit.Set("disabled", true)
		data := struct {
			Title                  string `json:"title"`
			Date                   string `json:"date"`
			EndDate                string `json:"end_date"`
			Requirements           string `json:"requirements"`
			Capacity               *int   `json:"max_participants,omitempty"`
			RequireAcknowledgement bool   `json:"require_acknowledgement"`
			PaidEntry              bool   `json:"paid_entry"`
			LeaderApproval         bool   `json:"leader_approval"`
		}{Title: title.Get("value").String(), Date: date.Get("value").String(), EndDate: end.Get("value").String(), Requirements: requirements.Get("value").String(), RequireAcknowledgement: requireAck.Get("checked").Bool(), PaidEntry: paid.Get("checked").Bool(), LeaderApproval: approval.Get("checked").Bool()}
		if value := capacity.Get("value").String(); value != "" {
			limit, err := strconv.Atoi(value)
			if err != nil {
				submit.Set("disabled", false)
				v.status.Set("textContent", "Enter a whole-number participant limit.")
				return nil
			}
			data.Capacity = &limit
		}
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, "/booking-v2/organiser", nil, data)
			if ctx.Err() != nil {
				return
			}
			submit.Set("disabled", false)
			if err != nil {
				v.status.Set("textContent", "Could not publish trip. Check the date and title.")
				return
			}
			form.Call("reset")
			v.load(ctx)
		}()
		return nil
	})
}

func (v *View) groupBooking(ctx context.Context, row js.Value, id string, acknowledged func() bool) {
	details := v.element(row, "details", "")
	v.element(details, "summary", "Book for other people")
	input := v.element(v.element(details, "label", "Search by participant name "), "input", "")
	input.Set("type", "search")
	input.Set("maxLength", 100)
	results := v.element(details, "div", "")
	selections := v.element(details, "div", "")
	type person struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	var selected []person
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
	v.button(details, "Find people", func(button js.Value) {
		term := strings.TrimSpace(input.Get("value").String())
		if len([]rune(term)) < 2 {
			results.Set("textContent", "Enter at least two characters.")
			return
		}
		button.Set("disabled", true)
		results.Set("textContent", "Searching...")
		go func() {
			var people []person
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
