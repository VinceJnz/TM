package tm2MembershipView

import (
	"fmt"
	"net/http"
	"syscall/js"

	"client1/v2/app/appCore"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
)

const Resource = "tm2MembershipOffers"

type offer struct {
	CycleID     int64  `json:"cycle_id"`
	VariantID   int64  `json:"variant_id"`
	ProductName string `json:"product_name"`
	VariantName string `json:"variant_name"`
	StartsOn    string `json:"starts_on"`
	EndsOn      string `json:"ends_on"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

type View struct {
	doc, root js.Value
	app       *appCore.AppCore
	load      httpProcessor.LoadScope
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
	v.root.Set("textContent", "")
}

func (v *View) FetchItems() {
	v.fetchOffers("")
}

func (v *View) fetchOffers(status string) {
	v.ResetView()
	v.root.Set("textContent", "Loading membership offers…")
	ticket := v.load.Start()
	go func() {
		var items []offer
		var manual []manualPayment
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, "/tm2/membership-offers", &items, nil)
		if err == nil {
			err = v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, "/tm2/my-manual-membership-payments", &manual, nil)
		}
		if !ticket.Finish(err) {
			return
		}
		v.root.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.root, v.FetchItems)
			return
		}
		pending := map[int64]bool{}
		for _, item := range manual {
			row := v.doc.Call("createElement", "div")
			text := item.reference() + " · " + item.ProductName + " · " + item.amount()
			if item.ReceivedOn == nil {
				pending[item.CycleID] = true
				text += " · Awaiting payment. Contact the club to arrange the exact payment and quote this reference."
			} else {
				text += " · Received " + *item.ReceivedOn
			}
			row.Set("textContent", text)
			viewHelpers.LayoutAdminRecord(row)
			v.root.Call("appendChild", row)
		}
		for _, item := range items {
			if !pending[item.CycleID] {
				v.renderOffer(item)
			}
		}
		if status != "" {
			viewHelpers.Feedback(v.root, status)
		} else if len(items) == 0 && len(manual) == 0 {
			viewHelpers.Feedback(v.root, "There are no membership offers available for your account.")
		}
	}()
}

func (v *View) renderOffer(item offer) {
	row := v.doc.Call("createElement", "div")
	price := fmt.Sprintf("%s %d minor units", item.Currency, item.AmountMinor)
	if item.Currency == "NZD" {
		price = fmt.Sprintf("NZ$%d.%02d", item.AmountMinor/100, item.AmountMinor%100)
	}
	row.Set("textContent", item.ProductName+" · "+item.VariantName+" · "+price+" · "+item.StartsOn+" to "+item.EndsOn+" (end date excluded)")
	if v.app.HasAccess(Resource, []string{http.MethodPost}, []string{"own", "any"}) {
		caption := "Continue to payment"
		if item.AmountMinor == 0 {
			caption = "Confirm membership"
		} else if item.Currency == "NZD" && item.AmountMinor < 50 {
			caption = "Arrange manual payment"
		}
		buy := viewHelpers.Button(func(js.Value, []js.Value) any {
			v.startCheckout(item)
			return nil
		}, v.doc, caption, "")
		viewHelpers.StyleButtonPrimary(buy)
		viewHelpers.Action(buy, http.MethodPost)
		row.Call("appendChild", buy)
	}
	viewHelpers.LayoutAdminRecord(row)
	v.root.Call("appendChild", row)
}

func (v *View) startCheckout(item offer) {
	viewHelpers.Pending(v.root, true)
	ticket := v.load.Start()
	go func() {
		var result struct {
			URL   string `json:"checkout_url"`
			State string `json:"state"`
		}
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, "/tm2/membership-checkout", &result, &item)
		if !ticket.Finish(err) {
			return
		}
		viewHelpers.Pending(v.root, false)
		if err == nil && result.URL != "" {
			js.Global().Get("location").Call("assign", result.URL)
			return
		}
		if err == nil && result.State == "confirmed" {
			v.fetchOffers("Membership confirmed.")
			return
		}
		if err == nil && result.State == "manual" {
			v.fetchOffers("Manual payment reference created.")
			return
		}
		message := "Membership checkout could not be opened. Please retry."
		if apiError := httpProcessor.FindAPIError(err); apiError != nil {
			message = apiError.Message
		}
		viewHelpers.Feedback(v.root, message)
	}()
}
