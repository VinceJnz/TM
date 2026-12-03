package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"syscall/js"
)

const InventoryVoucherResource = "/bookingV2Vouchers"
const inventoryVoucherPath = "/booking-v2/vouchers"

type inventoryVoucher struct {
	Code       string `json:"code"`
	VariantID  int    `json:"variant_id,omitempty"`
	FixedMinor int64  `json:"fixed_minor,omitempty"`
	Percent    int    `json:"percent,omitempty"`
	MaxUses    int    `json:"max_uses"`
	ExpiresOn  string `json:"expires_on"`
}

func NewInventoryVouchers(doc js.Value, app *appCore.AppCore) *View {
	v := New(doc, app, false)
	v.vouchers = true
	return v
}

func (v *View) vouchersPage(ctx context.Context) {
	if v.app.HasAccess("bookingV2Vouchers", []string{http.MethodPost}, []string{"any"}) {
		tools := v.element(v.root, "div", "")
		tools.Set("className", "tm-booking-actions")
		v.editHost = v.doc.Call("createElement", "div")
		v.rowEditor.Mount(v.root, v.editHost)
		add := v.button(tools, "Add voucher", func(button js.Value) {
			if v.rowEditor.Toggle(js.Undefined(), button) {
				v.voucherForm(ctx)
				v.rowEditor.Focus()
			}
		})
		viewHelpers.StyleButtonPrimary(add)
	}
	v.list = v.element(v.root, "div", "")
	v.loadVouchers(ctx)
}

func (v *View) voucherForm(ctx context.Context) {
	form := v.element(v.editHost, "form", "")
	code := v.element(v.element(form, "label", "Voucher code "), "input", "")
	code.Set("required", true)
	code.Set("maxLength", 40)
	expires := v.element(v.element(form, "label", "Last day of use "), "input", "")
	expires.Set("type", "date")
	expires.Set("required", true)
	limit := v.voucherNumber(form, "Maximum uses ", 10000)
	discountType := v.element(v.element(form, "label", "Discount type "), "select", "")
	v.element(discountType, "option", "Fixed amount").Set("value", "fixed")
	v.element(discountType, "option", "Percentage reduction").Set("value", "percent")
	amountLabel := v.element(form, "label", "Discount amount in NZ dollars ")
	discount := v.element(amountLabel, "input", "")
	discount.Set("inputMode", "decimal")
	discount.Set("pattern", "[0-9]{1,6}(\\.[0-9]{1,2})?")
	discount.Set("required", true)
	percentLabel := v.element(form, "label", "Discount percentage ")
	percent := v.element(percentLabel, "input", "")
	percent.Set("required", true)
	percent.Set("type", "number")
	percent.Set("min", 1)
	percent.Set("max", 100)
	percentLabel.Set("hidden", true)
	percent.Set("disabled", true)
	domEvents.Listen(discountType, "change", func(_ js.Value, _ []js.Value) any {
		byPercent := discountType.Get("value").String() == "percent"
		amountLabel.Set("hidden", byPercent)
		discount.Set("disabled", byPercent)
		percentLabel.Set("hidden", !byPercent)
		percent.Set("disabled", !byPercent)
		return nil
	})
	chooseStock := v.element(v.element(form, "label", "Restrict to stock (optional) "), "select", "")
	v.element(chooseStock, "option", "Any inventory variant").Set("value", "")
	chooseVariant := v.element(v.element(form, "label", "Restrict to variant "), "select", "")
	chooseVariant.Set("disabled", true)
	v.loadVoucherStock(ctx, chooseStock, chooseVariant)
	v.inventorySubmit(ctx, form, "Create voucher", inventoryVoucherPath, func() any {
		usage, usageErr := strconv.Atoi(limit.Get("value").String())
		variantID, _ := strconv.Atoi(chooseVariant.Get("value").String())
		if usageErr != nil || (chooseStock.Get("value").String() != "" && variantID <= 0) {
			return nil
		}
		input := inventoryVoucher{Code: code.Get("value").String(), VariantID: variantID, MaxUses: usage, ExpiresOn: expires.Get("value").String()}
		if discountType.Get("value").String() == "percent" {
			value, err := strconv.Atoi(percent.Get("value").String())
			if err != nil {
				return nil
			}
			input.Percent = value
		} else {
			amount, valid := dollarAmount(discount.Get("value").String(), 10000000)
			if !valid || amount == 0 {
				return nil
			}
			input.FixedMinor = amount
		}
		return input
	}, func() {
		v.rowEditor.Close(true)
		v.loadVouchers(ctx)
	})
	v.inlineCancel(form)
}

func (v *View) voucherNumber(form js.Value, label string, max int) js.Value {
	node := v.element(v.element(form, "label", label), "input", "")
	node.Set("required", true)
	node.Set("type", "number")
	node.Set("min", 1)
	node.Set("max", max)
	return node
}

func (v *View) loadVoucherStock(ctx context.Context, stock, variant js.Value) {
	go func() {
		var items []inventory
		if err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, inventoryPath, &items, nil); err != nil || ctx.Err() != nil {
			return
		}
		for _, item := range items {
			v.element(stock, "option", item.Name).Set("value", strconv.Itoa(item.ID))
		}
	}()
	domEvents.Listen(stock, "change", func(_ js.Value, _ []js.Value) any {
		id := stock.Get("value").String()
		variant.Set("textContent", "")
		variant.Set("disabled", true)
		if id == "" {
			return nil
		}
		go func() {
			var items []inventoryVariant
			err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, inventoryPath+"/"+id+"/variants", &items, nil)
			if ctx.Err() != nil || stock.Get("value").String() != id {
				return
			}
			if err != nil {
				v.element(variant, "option", "Could not load variants").Set("value", "")
				return
			}
			v.element(variant, "option", "Choose a variant").Set("value", "")
			for _, item := range items {
				v.element(variant, "option", item.Name).Set("value", strconv.Itoa(item.ID))
			}
			variant.Set("disabled", false)
		}()
		return nil
	})
}

func (v *View) loadVouchers(ctx context.Context) {
	v.status.Set("textContent", "Loading vouchers...")
	go func() {
		var items []inventoryVoucher
		err := v.app.HttpClient.RequestContext(ctx, http.MethodGet, inventoryVoucherPath, &items, nil)
		if ctx.Err() != nil {
			return
		}
		v.list.Set("textContent", "")
		if err != nil {
			v.status.Set("textContent", "Could not load vouchers.")
			v.button(v.list, "Retry vouchers", func(button js.Value) { button.Set("disabled", true); v.loadVouchers(ctx) })
			return
		}
		v.status.Set("textContent", "")
		if len(items) == 0 {
			v.element(v.list, "p", "No vouchers registered.").Set("className", "tm-empty")
		}
		for _, item := range items {
			discount := fmt.Sprintf("NZ$%d.%02d off", item.FixedMinor/100, item.FixedMinor%100)
			if item.Percent > 0 {
				discount = strconv.Itoa(item.Percent) + "% off"
			}
			row := v.element(v.list, "article", "")
			viewHelpers.AdminRecordFields(row, viewHelpers.RecordField{Label: "Voucher", Value: item.Code},
				viewHelpers.RecordField{Label: "Discount", Value: discount},
				viewHelpers.RecordField{Label: "Maximum uses", Value: strconv.Itoa(item.MaxUses)},
				viewHelpers.RecordField{Label: "Valid through", Value: item.ExpiresOn})
			viewHelpers.LayoutAdminRecord(row)
		}
	}()
}
