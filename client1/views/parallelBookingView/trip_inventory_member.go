package parallelBookingView

import (
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall/js"
	"time"
)

type tripInventoryPerson struct {
	memberChoice
	Confirmed bool `json:"confirmed"`
}

type tripInventorySelection struct {
	Person    memberChoice        `json:"person"`
	Option    tripInventoryOption `json:"option"`
	Arrival   string              `json:"arrival"`
	Departure string              `json:"departure"`
	Units     int                 `json:"units"`
}

type savedTripInventory struct {
	tripInventoryOption
	GuestID   int    `json:"guest_id"`
	GuestName string `json:"guest_name"`
	Arrival   string `json:"arrival"`
	Departure string `json:"departure"`
	Units     int    `json:"units"`
}

func (v *View) tripSelectionKey(trip int) string {
	return "tm-trip-inventory-" + strconv.Itoa(v.app.GetUser().UserID) + "-" + strconv.Itoa(trip)
}

func (v *View) tripSelections(trip int) []tripInventorySelection {
	var selected []tripInventorySelection
	data := js.Global().Get("sessionStorage").Call("getItem", v.tripSelectionKey(trip))
	if data.Truthy() {
		_ = json.Unmarshal([]byte(data.String()), &selected)
	}
	return selected
}

func (v *View) setTripSelections(trip int, selections []tripInventorySelection) {
	storage := js.Global().Get("sessionStorage")
	key := v.tripSelectionKey(trip)
	if len(selections) == 0 {
		storage.Call("removeItem", key)
	} else if data, err := json.Marshal(selections); err == nil {
		storage.Call("setItem", key, string(data))
	}
}

func (v *View) inventoryParticipants(trip int) []memberChoice {
	var people []memberChoice
	seen := map[int]bool{}
	for _, selection := range v.tripSelections(trip) {
		if id := selection.Person.ID; !seen[id] {
			people = append(people, selection.Person)
			seen[id] = true
			if len(people) == 25 {
				break
			}
		}
	}
	return people
}

func (v *View) tripInventorySelection(ctx context.Context, panel js.Value, trip trip) {
	endpoint := "/booking-v2/trips/" + strconv.Itoa(trip.ID)
	var load func()
	load = func() {
		panel.Set("textContent", "Loading trip participants…")
		go func() {
			var people []tripInventoryPerson
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint+"/inventory-people", &people, nil)
			var saved []savedTripInventory
			if err == nil {
				err = v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint+"/inventory-selections", &saved, nil)
			}
			if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
				return
			}
			panel.Set("textContent", "")
			if err != nil {
				v.reservationError(v.element(panel, "p", ""), err, "Could not load trip participants.")
				v.button(panel, "Retry trip participants", func(_ js.Value) { load() })
				return
			}
			selections := make([]tripInventorySelection, 0, len(saved))
			for _, item := range saved {
				selections = append(selections, tripInventorySelection{memberChoice{ID: item.GuestID, Name: item.GuestName}, item.tripInventoryOption, item.Arrival, item.Departure, item.Units})
			}
			v.setTripSelections(trip.ID, selections)
			v.tripInventoryPicker(ctx, panel, trip, endpoint, people)
		}()
	}
	load()
}

func (v *View) tripInventoryPicker(ctx context.Context, panel js.Value, trip trip, endpoint string, people []tripInventoryPerson) {
	fields := v.element(panel, "div", "")
	fields.Set("className", "tm-booking-fields")
	person := v.element(v.element(fields, "label", "Inventory for "), "select", "")
	participants := map[int]tripInventoryPerson{}
	addPerson := func(item tripInventoryPerson) {
		if _, known := participants[item.ID]; !known {
			v.element(person, "option", item.Name).Set("value", strconv.Itoa(item.ID))
		}
		participants[item.ID] = item
	}
	for _, item := range people {
		addPerson(item)
	}
	for _, selection := range v.tripSelections(trip.ID) {
		if _, known := participants[selection.Person.ID]; !known {
			addPerson(tripInventoryPerson{memberChoice: selection.Person})
		}
	}
	arrival := v.element(v.element(fields, "label", "Start date "), "input", "")
	departure := v.element(v.element(fields, "label", "End date "), "input", "")
	for _, input := range []js.Value{arrival, departure} {
		input.Set("type", "date")
		input.Set("min", trip.Date)
	}
	arrival.Set("value", trip.Date)
	departure.Set("value", trip.EndDate)
	if trip.EndDate == trip.Date {
		if day, err := time.Parse("2006-01-02", trip.Date); err == nil {
			departure.Set("value", day.AddDate(0, 0, 1).Format("2006-01-02"))
		}
	}
	if trip.Published {
		v.tripInventoryFindPerson(ctx, panel, endpoint, func(choice memberChoice) {
			if _, known := participants[choice.ID]; !known {
				addPerson(tripInventoryPerson{memberChoice: choice})
			}
			person.Set("value", strconv.Itoa(choice.ID))
			person.Call("dispatchEvent", js.Global().Get("Event").New("change"))
		})
	}
	optionsPanel := v.element(panel, "div", "")
	selectionPanel := v.element(panel, "div", "")
	feedback := v.element(panel, "p", "")
	feedback.Call("setAttribute", "role", "status")
	persist := func(selection tripInventorySelection, remove bool, saved func()) {
		panel.Set("inert", true)
		feedback.Set("textContent", "")
		go func() {
			err := v.app.HttpClient.RequestContext(ctx, http.MethodPost, endpoint+"/inventory-selections", nil, map[string]any{
				"guest_id": selection.Person.ID, "inventory_id": selection.Option.InventoryID, "variant_id": selection.Option.VariantID,
				"arrival": selection.Arrival, "departure": selection.Departure, "units": selection.Units, "remove": remove,
			})
			if ctx.Err() != nil || !panel.Get("isConnected").Bool() {
				return
			}
			panel.Set("inert", false)
			if err != nil {
				v.reservationError(feedback, err, "Could not save your inventory choice. Try again.")
				return
			}
			saved()
		}()
	}
	canReserve := v.reservationAccess(http.MethodPost)
	var renderSelections func()
	renderSelections = func() {
		selectionPanel.Set("textContent", "")
		for _, selection := range v.tripSelections(trip.ID) {
			row := v.element(selectionPanel, "article", "")
			row.Set("className", "tm-card tm-booking-card")
			v.element(row, "p", selection.Person.Name+" · "+selection.Option.label())
			v.element(row, "p", fmt.Sprintf("%s to %s · quantity %d · Estimated %s", selection.Arrival, selection.Departure, selection.Units, bookingMoney(selection.Option.TotalMinor*int64(selection.Units))))
			remove := func() {
				selections := v.tripSelections(trip.ID)
				for i, item := range selections {
					if sameInventorySelection(item, selection) {
						v.setTripSelections(trip.ID, append(selections[:i], selections[i+1:]...))
						break
					}
				}
				renderSelections()
			}
			if participants[selection.Person.ID].Confirmed && canReserve {
				v.tripInventoryQuote(ctx, row, trip.ID, selection, remove)
			} else if !participants[selection.Person.ID].Confirmed {
				v.element(row, "p", "You can reserve this once the participant’s trip place is confirmed.")
			}
			v.button(row, "Remove choice", func(_ js.Value) {
				if !row.Call("querySelector", "form[aria-busy=true]").Truthy() {
					persist(selection, true, remove)
				}
			})
		}
	}
	for _, input := range []js.Value{person, arrival, departure} {
		domEvents.Listen(input, "change", func(_ js.Value, _ []js.Value) any { optionsPanel.Set("textContent", ""); return nil })
	}
	v.button(panel, "Find matching variants", func(button js.Value) {
		guest := person.Get("value").String()
		id, _ := strconv.Atoi(guest)
		from, to := arrival.Get("value").String(), departure.Get("value").String()
		if id <= 0 || from == "" || to <= from {
			optionsPanel.Set("textContent", "Choose a participant and an end date after the start date.")
			return
		}
		button.Set("disabled", true)
		optionsPanel.Set("textContent", "Loading matching variants…")
		go func() {
			var options []tripInventoryOption
			query := url.Values{"guest": {guest}, "arrival": {from}, "departure": {to}}
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint+"/inventory?"+query.Encode(), &options, nil)
			if ctx.Err() != nil || !button.Get("isConnected").Bool() {
				return
			}
			button.Set("disabled", false)
			if guest != person.Get("value").String() || from != arrival.Get("value").String() || to != departure.Get("value").String() {
				return
			}
			optionsPanel.Set("textContent", "")
			if err != nil {
				v.reservationError(optionsPanel, err, "Could not load matching variants. Try again.")
				return
			}
			if len(options) == 0 {
				optionsPanel.Set("textContent", "No offered variants match this person and these dates.")
				return
			}
			for _, option := range options {
				row := v.element(optionsPanel, "div", option.label()+" · "+bookingMoney(option.TotalMinor))
				if canReserve {
					quantity := js.Undefined()
					if option.Kind == "equipment" {
						quantity = v.element(v.element(row, "label", "Quantity "), "input", "")
						quantity.Set("type", "number")
						quantity.Set("min", 1)
						quantity.Set("max", option.Units)
						quantity.Set("value", "1")
					}
					v.button(row, "Choose variant", func(_ js.Value) {
						units := 1
						if quantity.Truthy() {
							if !quantity.Call("reportValidity").Bool() || quantity.Get("value").String() == "" {
								return
							}
							units, _ = strconv.Atoi(quantity.Get("value").String())
						}
						choice := tripInventorySelection{participants[id].memberChoice, option, from, to, units}
						persist(choice, false, func() {
							selected := v.tripSelections(trip.ID)
							for i, existing := range selected {
								if sameInventorySelection(existing, choice) {
									selected[i] = choice
									v.setTripSelections(trip.ID, selected)
									renderSelections()
									return
								}
							}
							v.setTripSelections(trip.ID, append(selected, choice))
							renderSelections()
						})
					})
				}
				viewHelpers.LayoutAdminRecord(row)
			}
		}()
	})
	panel.Call("appendChild", optionsPanel)
	panel.Call("appendChild", selectionPanel)
	renderSelections()
}

func sameInventorySelection(a, b tripInventorySelection) bool {
	return a.Person.ID == b.Person.ID && a.Option.InventoryID == b.Option.InventoryID && a.Arrival == b.Arrival && a.Departure == b.Departure
}

func (v *View) tripInventoryFindPerson(ctx context.Context, panel js.Value, endpoint string, choose func(memberChoice)) {
	v.inventoryDisclosure(panel, "Find another participant", func(content js.Value) {
		name := v.element(v.element(content, "label", "Participant name "), "input", "")
		name.Set("type", "search")
		name.Set("maxLength", 100)
		results := v.element(content, "div", "")
		v.button(content, "Search participants", func(button js.Value) {
			term := strings.TrimSpace(name.Get("value").String())
			if len([]rune(term)) < 2 {
				results.Set("textContent", "Enter at least two characters.")
				return
			}
			button.Set("disabled", true)
			go func() {
				var people []memberChoice
				err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint+"/people?q="+url.QueryEscape(term), &people, nil)
				if ctx.Err() != nil || !results.Get("isConnected").Bool() {
					return
				}
				button.Set("disabled", false)
				results.Set("textContent", "")
				if err != nil {
					v.reservationError(results, err, "Could not find participants. Try again.")
					return
				}
				if len(people) == 0 {
					results.Set("textContent", "No matching participants.")
				}
				for _, person := range people {
					v.button(results, person.Name, func(_ js.Value) { choose(person); content.Get("parentElement").Set("open", false) })
				}
			}()
		})
	})
}

func (v *View) tripInventoryQuote(ctx context.Context, row js.Value, tripID int, selection tripInventorySelection, saved func()) {
	form := v.element(row, "form", "")
	voucher := v.element(v.element(form, "label", "Voucher code (optional) "), "input", "")
	voucher.Set("maxLength", 40)
	v.inventorySubmit(ctx, form, "Review inventory price", reservationPath, func() any {
		return map[string]any{
			"inventory_id": selection.Option.InventoryID, "variant_id": selection.Option.VariantID,
			"trip_id": tripID, "guest_id": selection.Person.ID, "arrival": selection.Arrival, "departure": selection.Departure,
			"units": selection.Units, "voucher_code": voucher.Get("value").String(),
		}
	}, func() {
		saved()
		if v.bookingContext != nil && v.list.Truthy() {
			v.loadReservations(ctx)
			v.list.Call("focus")
		}
	})
}
