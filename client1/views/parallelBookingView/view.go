package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"context"
	"net/http"
	"strconv"
	"syscall/js"
)

const MemberResource = "/bookingV2"
const OrganiserResource = "/bookingV2Organiser"

type trip struct {
	ID           int    `json:"id"`
	Title        string `json:"title"`
	Date         string `json:"date"`
	EndDate      string `json:"end_date"`
	Leader       string `json:"leader"`
	Requirements string `json:"requirements"`
	Joined       bool   `json:"joined"`
}

type View struct {
	doc, root, list, status js.Value
	app                     *appCore.AppCore
	organiser               bool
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
	go func() {
		var trips []trip
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, path, &trips, nil)
		if ctx.Err() != nil {
			return
		}
		v.status.Set("textContent", "")
		v.list.Set("textContent", "")
		if err != nil {
			v.status.Set("textContent", "Could not load trips.")
			v.button(v.list, "Retry", func(button js.Value) { button.Set("disabled", true); v.load(ctx) })
			return
		}
		if len(trips) == 0 {
			v.list.Set("textContent", "No trips to show.")
		}
		for _, item := range trips {
			v.renderTrip(ctx, item)
		}
	}()
}

func (v *View) renderTrip(ctx context.Context, item trip) {
	row := v.element(v.list, "article", "")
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
	method, label := http.MethodPost, "Confirm booking"
	if item.Joined {
		v.element(row, "p", "Confirmed")
		method, label = http.MethodDelete, "Cancel booking"
	}
	if !v.app.HasAccess("bookingV2", []string{method}, []string{"own", "any"}) {
		return
	}
	v.button(row, label, func(button js.Value) {
		if item.Joined && !js.Global().Call("confirm", "Cancel your trip booking?").Bool() {
			return
		}
		button.Set("disabled", true)
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, method, "/booking-v2/trips/"+id+"/attendance", nil, nil)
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
	submit := v.element(form, "button", "Publish free trip")
	submit.Set("type", "submit")
	v.element(form, "p", "You will be listed as the trip leader.")
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		submit.Set("disabled", true)
		data := map[string]string{"title": title.Get("value").String(), "date": date.Get("value").String(), "end_date": end.Get("value").String(), "requirements": requirements.Get("value").String()}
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
