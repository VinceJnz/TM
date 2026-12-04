package tm2BookingView

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"syscall/js"

	"client1/v2/app/api"
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/userView"
	"client1/v2/views/utils/viewHelpers"
)

type eventPersonEditor struct {
	root  js.Value
	read  func() (api.TM2EventParticipant, bool)
	close func()
	load  func()
}

type eventProductChoice struct {
	selectBox js.Value
	offers    map[string]api.TM2EventOffer
}

func (v *View) eventPerson(definition api.TM2EventBookingForm, index int, self bool) *eventPersonEditor {
	key := fmt.Sprintf("tm2-event-person-%d", index)
	root := v.doc.Call("createElement", "fieldset")
	root.Set("className", "tm-participant-group")
	legend := v.doc.Call("createElement", "legend")
	legend.Set("textContent", fmt.Sprintf("Participant %d", index))
	fields := v.doc.Call("createElement", "div")
	fields.Set("className", "tm-booking-fields")
	root.Call("append", legend, fields)
	kindGroup, kind := v.eventSelect(key+"-kind", "Who is attending?")
	kind.Call("append", v.eventOption("self", "Me"), v.eventOption("account", "Someone with an account"), v.eventOption("guest", "A guest without an account"))
	kind.Set("value", "guest")
	if self {
		kind.Set("value", "self")
	}
	guest := v.doc.Call("createElement", "fieldset")
	guestFields := v.doc.Call("createElement", "div")
	guestFields.Set("className", "tm-booking-fields")
	guest.Call("appendChild", guestFields)
	nameGroup, name := viewHelpers.StringEdit("", v.doc, "Guest name", "text", key+"-name")
	name.Set("required", true)
	name.Set("maxLength", 255)
	birthGroup, birth := viewHelpers.StringEdit("", v.doc, "Guest date of birth", "date", key+"-birth")
	birth.Set("required", true)
	birth.Set("max", definition.StartsOn)
	guestFields.Call("append", nameGroup, birthGroup)
	startGroup, start := viewHelpers.StringEdit(definition.StartsOn, v.doc, "Start date", "date", key+"-start")
	endGroup, end := viewHelpers.StringEdit(definition.EndsOn, v.doc, "End date (excluded)", "date", key+"-end")
	for _, date := range []js.Value{start, end} {
		date.Set("min", definition.StartsOn)
		date.Set("max", definition.EndsOn)
		date.Set("required", true)
	}
	products := v.doc.Call("createElement", "div")
	products.Call("setAttribute", "aria-live", "polite")
	questions := v.doc.Call("createElement", "div")
	questions.Set("className", "tm-booking-fields")
	readers := map[string]func() any{}
	for _, question := range definition.Questions {
		readers[question.Key] = viewHelpers.QuestionField(v.doc, questions, question, nil)
	}

	var scope httpProcessor.LoadScope
	var accountID int
	var choices []eventProductChoice
	identity := func() (api.TM2EventPerson, bool) {
		switch kind.Get("value").String() {
		case "self":
			id := v.app.GetUser().UserID
			return api.TM2EventPerson{AccountID: &id}, id > 0
		case "account":
			id := accountID
			return api.TM2EventPerson{AccountID: &id}, id > 0
		default:
			day := birth.Get("value").String()
			return api.TM2EventPerson{DisplayName: strings.TrimSpace(name.Get("value").String()), BirthDate: day}, day != ""
		}
	}
	var load func()
	load = func() {
		scope.Cancel()
		choices = nil
		products.Set("textContent", "")
		person, ok := identity()
		if !ok {
			return
		}
		products.Set("textContent", "Loading eligible products…")
		ticket := scope.Start()
		go func() {
			var items []api.TM2EventOffer
			err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, eventURL(definition.ID)+"/participant-offers", &items, &person)
			if !ticket.Finish(err) || !root.Get("isConnected").Bool() {
				return
			}
			products.Set("textContent", "")
			if err != nil {
				viewHelpers.RenderRetry(products, load)
				return
			}
			if len(items) == 0 {
				products.Set("textContent", "No eligible products for this participant. Check their details.")
				return
			}
			choices = v.renderEventProducts(products, key, items)
		}()
	}
	clearAnswers := func() {
		inputs := questions.Call("querySelectorAll", "input,select,textarea")
		for i := 0; i < inputs.Length(); i++ {
			input := inputs.Index(i)
			if input.Get("multiple").Truthy() {
				input.Set("selectedIndex", -1)
			} else {
				input.Set("value", "")
			}
		}
	}
	picker, _, closePicker := userView.NewPersonAutocomplete(v.doc, v.app.HttpClient, 0, "", "Find an account", key+"-lookup",
		"/tm2/booking-participants", func(person userView.PersonMatch) {
			if accountID != person.ID {
				clearAnswers()
			}
			accountID = person.ID
			load()
		})
	showIdentity := func() {
		kindValue := kind.Get("value").String()
		picker.Set("hidden", kindValue != "account")
		picker.Set("disabled", kindValue != "account")
		guest.Set("hidden", kindValue != "guest")
		guest.Set("disabled", kindValue != "guest")
	}
	showIdentity()
	domEvents.Listen(kind, "change", func(js.Value, []js.Value) any {
		closePicker()
		clearAnswers()
		showIdentity()
		load()
		return nil
	})
	domEvents.Listen(birth, "change", func(js.Value, []js.Value) any { load(); return nil })
	fields.Call("append", kindGroup, picker, guest, startGroup, endGroup)
	root.Call("append", products, questions)
	return &eventPersonEditor{
		root: root,
		load: load,
		close: func() {
			closePicker()
			scope.Cancel()
		},
		read: func() (api.TM2EventParticipant, bool) {
			person, ok := identity()
			draft := api.TM2EventParticipant{
				TM2EventPerson: person,
				StartDate:      start.Get("value").String(),
				EndDate:        end.Get("value").String(),
				Answers:        map[string]json.RawMessage{},
			}
			if !ok || draft.EndDate <= draft.StartDate {
				return draft, false
			}
			for _, product := range choices {
				if offer, found := product.offers[product.selectBox.Get("value").String()]; found {
					draft.Choices = append(draft.Choices, api.TM2EventChoice{VariantID: offer.ID, PriceMinor: offer.PriceMinor})
				}
			}
			for question, read := range readers {
				if answer := read(); answer != nil {
					draft.Answers[question], _ = json.Marshal(answer)
				}
			}
			return draft, len(draft.Choices) > 0
		},
	}
}

func (v *View) renderEventProducts(parent js.Value, prefix string, offers []api.TM2EventOffer) []eventProductChoice {
	positions := map[int64]int{}
	choices := []eventProductChoice{}
	for _, offer := range offers {
		index, found := positions[offer.ProductID]
		if !found {
			index = len(choices)
			positions[offer.ProductID] = index
			group, selectBox := v.eventSelect(prefix+"-product-"+strconv.FormatInt(offer.ProductID, 10), offer.ProductName)
			prompt := "No product"
			if offer.Required {
				selectBox.Set("required", true)
				prompt = "Select a variant"
			}
			selectBox.Call("appendChild", v.eventOption("", prompt))
			parent.Call("appendChild", group)
			choices = append(choices, eventProductChoice{selectBox: selectBox, offers: map[string]api.TM2EventOffer{}})
		}
		choice := choices[index]
		key := strconv.FormatInt(offer.ID, 10)
		choice.offers[key] = offer
		choice.selectBox.Call("appendChild", v.eventOption(key,
			fmt.Sprintf("%s · %s %s", offer.VariantName, price(offer.PriceMinor, offer.Currency), directUnit(offer.ChargeUnit))))
	}
	return choices
}

func (v *View) eventSelect(id, label string) (js.Value, js.Value) {
	group := v.doc.Call("createElement", "div")
	group.Set("className", "input-group")
	selectBox := v.doc.Call("createElement", "select")
	selectBox.Set("id", id)
	group.Call("append", viewHelpers.Label(v.doc, label, id), selectBox)
	return group, selectBox
}

func (v *View) eventOption(value, label string) js.Value {
	option := v.doc.Call("createElement", "option")
	option.Set("value", value)
	option.Set("textContent", label)
	return option
}
