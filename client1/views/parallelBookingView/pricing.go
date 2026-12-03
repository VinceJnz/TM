package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"syscall/js"
	"time"
)

type priceRow struct {
	Seasonal    bool   `json:"seasonal,omitempty"`
	OfferingID  int    `json:"offering_id"`
	VariantID   int    `json:"variant_id"`
	Offering    string `json:"offering"`
	Variant     string `json:"variant"`
	Unit        string `json:"unit"`
	EffectiveOn string `json:"effective_on"`
	AmountMinor *int64 `json:"amount_minor"`
}

type priceCategory struct {
	label, listPath, resource string
	scopes                    []string
}

func NewPricing(doc js.Value, app *appCore.AppCore) *View {
	v := New(doc, app, false)
	v.pricing = true
	return v
}

func bookingMoney(minor int64) string {
	if minor == 0 {
		return "Free"
	}
	return fmt.Sprintf("NZ$%d.%02d", minor/100, minor%100)
}

func (v *View) pricingPage(ctx context.Context) {
	v.status.Set("textContent", "")
	filters := v.element(v.root, "div", "")
	filters.Set("className", "tm-schedule-filters")
	filter := v.element(v.element(filters, "label", "Category "), "select", "")
	v.element(filter, "option", "Choose a category").Set("value", "")
	receipt := v.element(v.root, "p", "")
	receipt.Call("setAttribute", "role", "status")
	rows := v.element(v.root, "div", "")
	nav := v.element(v.root, "div", "")
	categories := map[string]priceCategory{}
	add := func(key string, item priceCategory) {
		categories[key] = item
		v.element(filter, "option", item.label).Set("value", key)
	}
	anyScope := []string{"any"}
	tripScopes := []string{"own", "any"}
	if v.app.HasAccess("bookingV2Organiser", []string{http.MethodGet}, tripScopes) {
		add("trip", priceCategory{"Trip", "/booking-v2/organiser/pricing?", "bookingV2Organiser", tripScopes})
	}
	if v.app.HasAccess("bookingV2MembershipAdmin", []string{http.MethodGet}, anyScope) {
		add("membership", priceCategory{"Membership", membershipAdminPath + "/pricing?", "bookingV2MembershipAdmin", anyScope})
	}
	var cancelLoad context.CancelFunc
	var activeEditor js.Value
	var selected string
	canCloseEditor := func() bool {
		if activeEditor.Truthy() && activeEditor.Call("querySelector", "form[aria-busy=true]").Truthy() {
			return false
		}
		return !activeEditor.Truthy() || !activeEditor.Call("querySelector", "[data-admin-dirty]").Truthy() ||
			js.Global().Call("confirm", "Discard the unsaved price?").Bool()
	}
	var load func(int)
	load = func(offset int) {
		if cancelLoad != nil {
			cancelLoad()
		}
		loadCtx, cancel := context.WithCancel(ctx)
		cancelLoad = cancel
		activeEditor = js.Undefined()
		rows.Set("textContent", "")
		nav.Set("textContent", "")
		category, ok := categories[selected]
		if !ok {
			v.status.Set("textContent", "")
			return
		}
		v.status.Set("textContent", "Loading prices...")
		go func() {
			var items []priceRow
			err := v.app.HttpClient.RequestContext(loadCtx, http.MethodGet, category.listPath+"offset="+strconv.Itoa(offset), &items, nil)
			if loadCtx.Err() != nil {
				return
			}
			v.status.Set("textContent", "")
			if err != nil {
				v.reservationError(v.status, err, "Could not load prices.")
				v.button(nav, "Retry prices", func(_ js.Value) { load(offset) })
				return
			}
			if len(items) == 0 {
				v.element(rows, "p", "There are no offerings in this category.")
			}
			hasNext := len(items) > 50
			if hasNext {
				items = items[:50]
			}
			for _, item := range items {
				v.renderPriceRow(loadCtx, rows, category, item, &activeEditor, canCloseEditor, receipt, func() { load(offset) })
			}
			if offset > 0 {
				v.button(nav, "Previous page", func(_ js.Value) {
					if canCloseEditor() {
						load(offset - 50)
					}
				})
			}
			if hasNext {
				v.button(nav, "Next page", func(_ js.Value) {
					if canCloseEditor() {
						load(offset + 50)
					}
				})
			}
		}()
	}
	domEvents.Listen(filter, "change", func(_ js.Value, _ []js.Value) any {
		if !canCloseEditor() {
			filter.Set("value", selected)
			return nil
		}
		selected = filter.Get("value").String()
		receipt.Set("textContent", "")
		load(0)
		return nil
	})
	selectFirst := func() {
		if selected == "" && filter.Get("length").Int() > 1 {
			filter.Set("selectedIndex", 1)
			selected = filter.Get("value").String()
			load(0)
		}
	}
	selectFirst()
	if v.app.HasAccess("bookingV2Inventory", []string{http.MethodGet}, anyScope) {
		categoryStatus := v.element(v.root, "div", "")
		v.loadBookingCategories(ctx, categoryStatus, inventoryPath+"/categories", func(items []inventoryCategory) {
			for _, item := range items {
				key := strconv.Itoa(item.ID)
				add(key, priceCategory{item.Name, inventoryPath + "/pricing?category=" + key + "&", "bookingV2Inventory", anyScope})
			}
			selectFirst()
		})
	}
}

func (v *View) renderPriceRow(ctx context.Context, parent js.Value, category priceCategory, item priceRow, activeEditor *js.Value, canClose func() bool, receipt js.Value, reload func()) {
	row := v.element(parent, "article", "")
	rate := "No price set"
	if item.AmountMinor != nil {
		rate = bookingMoney(*item.AmountMinor)
		if *item.AmountMinor != 0 && item.Unit != "" {
			rate += " per " + item.Unit
		}
	}
	name := item.Offering
	if item.Variant != "" {
		name += " · " + item.Variant
	}
	viewHelpers.AdminRecordFields(row, viewHelpers.RecordField{Label: "Offering", Value: name},
		viewHelpers.RecordField{Label: "Current rate", Value: rate},
		viewHelpers.RecordField{Label: "Effective from", Value: item.EffectiveOn})
	offering, variant := strconv.Itoa(item.OfferingID), strconv.Itoa(item.VariantID)
	endpoint := ""
	switch category.resource {
	case "bookingV2Inventory":
		if item.VariantID != 0 {
			endpoint = inventoryPath + "/" + offering + "/variants/" + variant + "/prices"
		}
	case "bookingV2MembershipAdmin":
		endpoint = membershipAdminPath + "/" + offering + "/prices"
	case "bookingV2Organiser":
		if item.VariantID != 0 {
			endpoint = "/booking-v2/organiser/" + offering + "/variants/" + variant + "/prices"
		}
	}
	canPublish := v.app.HasAccess(category.resource, []string{http.MethodPost}, category.scopes)
	if endpoint != "" && canPublish {
		label := "Publish new rate"
		if item.AmountMinor == nil {
			label = "Set price"
		}
		v.button(row, label, func(button js.Value) {
			if !canClose() {
				return
			}
			if activeEditor.Truthy() {
				sameRow := activeEditor.Get("parentElement").Equal(row)
				activeEditor.Call("remove")
				*activeEditor = js.Undefined()
				if sameRow {
					button.Call("focus")
					return
				}
			}
			editor := v.element(row, "div", "")
			editor.Set("className", "tm-admin-inline-edit")
			*activeEditor = editor
			receipt.Set("textContent", "")
			form := v.dollarPriceForm(ctx, editor, endpoint, category.resource, item.Seasonal, func(price inventoryPrice) {
				receipt.Set("textContent", name+" · "+rateReceipt(price))
				reload()
			})
			v.button(form.Call("querySelector", ".form-button-row"), "Cancel", func(_ js.Value) {
				if canClose() {
					editor.Call("remove")
					*activeEditor = js.Undefined()
					button.Call("focus")
				}
			})
			form.Call("querySelector", "input").Call("focus")
		})
	} else if item.AmountMinor == nil && canPublish && category.resource == "bookingV2Organiser" {
		v.button(row, "Add entry variant", func(button js.Value) {
			if !canClose() {
				return
			}
			if activeEditor.Truthy() {
				sameRow := activeEditor.Get("parentElement").Equal(row)
				activeEditor.Call("remove")
				*activeEditor = js.Undefined()
				if sameRow {
					button.Call("focus")
					return
				}
			}
			editor := v.element(row, "div", "")
			editor.Set("className", "tm-admin-inline-edit")
			*activeEditor = editor
			v.tripEntryEditor(ctx, editor, offering, reload)
			v.button(editor, "Cancel", func(_ js.Value) {
				if canClose() {
					editor.Call("remove")
					*activeEditor = js.Undefined()
					button.Call("focus")
				}
			})
		})
	} else if item.AmountMinor == nil && canPublish && category.resource == "bookingV2Inventory" {
		v.button(row, "Manage variants", func(_ js.Value) {
			js.Global().Get("location").Set("hash", "/bookingv2inventory")
		})
	}
	viewHelpers.LayoutAdminRecord(row)
	if endpoint != "" {
		v.inventoryDisclosure(row, "Rate history", func(panel js.Value) {
			var loadHistory func()
			loadHistory = func() {
				panel.Set("textContent", "Loading rate history...")
				go func() {
					var prices []inventoryPrice
					err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, endpoint, &prices, nil)
					if ctx.Err() != nil {
						return
					}
					panel.Set("textContent", "")
					if err != nil {
						v.button(panel, "Retry rate history", func(_ js.Value) { loadHistory() })
						return
					}
					if len(prices) == 0 {
						v.element(panel, "p", "No rates published.")
					}
					v.renderRateHistory(ctx, panel, endpoint, category.resource, prices, loadHistory)
				}()
			}
			loadHistory()
		})
	}
}

func (v *View) dollarPriceForm(ctx context.Context, parent js.Value, endpoint, resource string, seasonal bool, saved func(inventoryPrice)) js.Value {
	form := v.element(parent, "form", "")
	fields := v.element(form, "div", "")
	fields.Set("className", "tm-booking-fields")
	effective := v.element(v.element(fields, "label", "Effective from "), "input", "")
	effective.Set("type", "date")
	effective.Set("required", true)
	amount := v.element(v.element(fields, "label", "Price in NZ dollars "), "input", "")
	amount.Set("inputMode", "decimal")
	amount.Set("pattern", "[0-9]{1,6}(\\.[0-9]{1,2})?")
	amount.Set("required", true)
	amount.Set("maxLength", 9)
	maximum := int64(99999999)
	if resource == "bookingV2Inventory" {
		maximum = 10000000
	}
	var rangeFields *seasonalRateFields
	if resource == "bookingV2Inventory" {
		rangeFields = v.seasonalRateInputs(form, seasonal)
	}
	var draft js.Value
	var submitted inventoryPrice
	v.inventoryFormSubmit(ctx, form, "Publish price", endpoint, func(submitter js.Value) any {
		minor, ok := dollarAmount(amount.Get("value").String(), maximum)
		if !ok {
			return nil
		}
		price := inventoryPrice{EffectiveOn: effective.Get("value").String(), AmountMinor: minor, Draft: draft.Truthy() && draft.Equal(submitter)}
		start, length, valid := rangeFields.values()
		if !valid {
			return nil
		}
		price.SeasonStartDay, price.SeasonLength = start, length
		submitted = price
		return price
	}, func() { saved(submitted) })
	if resource == "bookingV2Inventory" {
		draft = v.element(form.Call("querySelector", ".form-button-row"), "button", "Save draft")
		draft.Set("type", "submit")
	}
	return form
}

func rateReceipt(price inventoryPrice) string {
	if price.Draft {
		return "Draft saved · " + rateHistoryLabel(price)
	}
	return "Price published · " + rateHistoryLabel(price)
}

type seasonalRateFields struct {
	start, end js.Value
	required   bool
}

func (v *View) seasonalRateInputs(parent js.Value, required bool) *seasonalRateFields {
	inputs := &seasonalRateFields{required: required}
	render := func(panel js.Value) {
		fields := v.element(panel, "div", "")
		fields.Set("className", "tm-booking-fields")
		inputs.start = v.element(v.element(fields, "label", "Season starts (DD/MM) "), "input", "")
		inputs.end = v.element(v.element(fields, "label", "Season ends, inclusive (DD/MM) "), "input", "")
		for _, field := range []js.Value{inputs.start, inputs.end} {
			field.Set("required", required)
			field.Set("maxLength", 5)
			field.Set("pattern", "[0-9]{2}/[0-9]{2}")
		}
		v.element(panel, "p", "The seasonal dates repeat each year.")
	}
	if required {
		render(parent)
	} else {
		v.inventoryDisclosure(parent, "Seasonal dates", render)
	}
	return inputs
}

func (fields *seasonalRateFields) values() (*int, *int, bool) {
	if fields == nil || !fields.start.Truthy() {
		return nil, nil, true
	}
	from, to := fields.start.Get("value").String(), fields.end.Get("value").String()
	if from == "" && to == "" && !fields.required {
		return nil, nil, true
	}
	start, startErr := time.Parse("02/01/2006", from+"/2001")
	end, endErr := time.Parse("02/01/2006", to+"/2001")
	if startErr != nil || endErr != nil {
		return nil, nil, false
	}
	day, length := start.YearDay(), (end.YearDay()-start.YearDay()+365)%365+1
	return &day, &length, true
}

func dollarAmount(value string, maximum int64) (int64, bool) {
	dollars, cents, _ := strings.Cut(value, ".")
	whole, err := strconv.ParseUint(dollars, 10, 32)
	if err != nil || len(cents) > 2 {
		return 0, false
	}
	fraction, err := strconv.ParseUint((cents + "00")[:2], 10, 8)
	if err != nil {
		return 0, false
	}
	minor := int64(whole*100 + fraction)
	return minor, minor <= maximum
}
