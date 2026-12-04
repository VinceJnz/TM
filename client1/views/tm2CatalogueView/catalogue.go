package tm2CatalogueView

import (
	"fmt"
	"net/http"
	"syscall/js"

	"client1/v2/app/api"
	"client1/v2/app/appCore"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
)

const Resource = "tm2Catalogue"
const path = "/tm2/catalogue/admin"

type View struct {
	doc, root, list, createHost js.Value
	app                         *appCore.AppCore
	listLoad, choicesLoad, save httpProcessor.LoadScope
	page                        httpProcessor.Page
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
	v.listLoad.Cancel()
	v.choicesLoad.Cancel()
	v.save.Cancel()
	v.root.Set("textContent", "")
	v.page = httpProcessor.Page{}
}

func (v *View) FetchItems() {
	v.ResetView()
	v.createHost = v.doc.Call("createElement", "div")
	v.list = v.doc.Call("createElement", "div")
	if v.app.HasAccess(Resource, []string{http.MethodPost}, []string{"any"}) {
		v.root.Call("appendChild", v.createHost)
		v.renderAdd(false)
	}
	v.root.Call("appendChild", v.list)
	v.fetchPage()
}

func (v *View) fetchPage() {
	ticket := v.listLoad.Start()
	page := v.page.Snapshot()
	v.list.Set("textContent", "Loading products…")
	go func() {
		var products []api.TM2CatalogueProduct
		err := v.app.HttpClient.PageRequestContext(ticket.Context, &page, http.MethodGet, path, &products, nil)
		if !ticket.Finish(err) {
			return
		}
		v.page = page
		v.list.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.list, v.fetchPage)
			return
		}
		for _, product := range products {
			v.renderProduct(product)
		}
		viewHelpers.EmptyState(v.list, len(products))
		viewHelpers.PageControls(v.list, &v.page, len(products), v.fetchPage)
	}()
}

func (v *View) renderProduct(product api.TM2CatalogueProduct) {
	row := v.doc.Call("createElement", "div")
	row.Set("textContent", product.Name)
	related := v.doc.Call("createElement", "div")
	for _, pool := range product.StockPools {
		entry := v.doc.Call("createElement", "p")
		entry.Set("textContent", fmt.Sprintf("%s · capacity %d · %s", pool.Name, pool.Quantity, stockLabels[pool.Unit]))
		related.Call("appendChild", entry)
	}
	for _, variant := range product.Variants {
		entry := v.doc.Call("createElement", "p")
		entry.Set("textContent", fmt.Sprintf("%s · %s · %s", variant.Name, variant.StockCode, priceLabel(variant)))
		related.Call("appendChild", entry)
	}
	viewHelpers.LayoutDisclosureRecord(row, related, fmt.Sprintf("tm2-product-%d", product.ID), func(bool) {})
	v.list.Call("appendChild", row)
}

func priceLabel(item api.TM2CatalogueVariant) string {
	return fmt.Sprintf("%s %d.%02d", item.Currency, item.PriceMinor/100, item.PriceMinor%100)
}

func (v *View) renderAdd(focus bool) {
	v.createHost.Set("textContent", "")
	add := viewHelpers.Button(func(js.Value, []js.Value) any {
		v.loadChoices()
		return nil
	}, v.doc, "Add product", "")
	viewHelpers.Action(add, http.MethodPost)
	v.createHost.Call("appendChild", add)
	if focus {
		add.Call("focus")
	}
}

func (v *View) loadChoices() {
	ticket := v.choicesLoad.Start()
	v.createHost.Set("textContent", "Loading catalogue choices…")
	go func() {
		var choices api.TM2CatalogueChoices
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodGet, path+"/choices", &choices, nil)
		if !ticket.Finish(err) {
			return
		}
		v.createHost.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(v.createHost, v.loadChoices)
			return
		}
		v.renderCreate(choices)
	}()
}

func (v *View) publish(form js.Value, product api.TM2CatalogueProduct) {
	viewHelpers.Pending(form, true)
	ticket := v.save.Start()
	go func() {
		err := v.app.HttpClient.RequestContext(ticket.Context, http.MethodPost, path, nil, &product)
		if !ticket.Finish(err) {
			return
		}
		viewHelpers.Pending(form, false)
		if err != nil {
			message := "The product could not be saved. Please retry."
			if typed := httpProcessor.FindAPIError(err); typed != nil {
				message = typed.Message
			}
			viewHelpers.Feedback(v.createHost, message)
			return
		}
		v.renderAdd(true)
		viewHelpers.Feedback(v.root, "Product published.")
		v.fetchPage()
	}()
}
