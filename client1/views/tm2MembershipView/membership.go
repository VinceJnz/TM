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
	v.ResetView()
	v.root.Set("textContent", "Loading membership offers…")
	ticket := v.load.Start()
	go func() {
		var items []offer
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, "/tm2/membership-offers", &items, nil)
		if !ticket.Finish(err) {
			return
		}
		v.root.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.root, v.FetchItems)
			return
		}
		for _, item := range items {
			v.renderOffer(item)
		}
		if len(items) == 0 {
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
		buy := viewHelpers.Button(func(js.Value, []js.Value) any {
			v.startCheckout(item)
			return nil
		}, v.doc, "Continue to payment", "")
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
			URL string `json:"checkout_url"`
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
		message := "Membership checkout could not be opened. Please retry."
		if apiError := httpProcessor.FindAPIError(err); apiError != nil {
			message = apiError.Message
		}
		viewHelpers.Feedback(v.root, message)
	}()
}
