package parallelBookingView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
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
	v.list = v.element(v.root, "ul", "")
	v.loadVouchers(ctx)
	if !v.app.HasAccess("bookingV2Vouchers", []string{http.MethodPost}, []string{"any"}) {
		return
	}
	form := v.element(v.root, "form", "")
	code := v.element(v.element(form, "label", "Voucher code "), "input", "")
	code.Set("required", true)
	code.Set("maxLength", 40)
	expires := v.element(v.element(form, "label", "Last day of use "), "input", "")
	expires.Set("type", "date")
	expires.Set("required", true)
	limit := v.voucherNumber(form, "Maximum uses ", 10000)
	discountType := v.element(v.element(form, "label", "Discount type "), "select", "")
	v.element(discountType, "option", "Fixed amount (NZ cents)").Set("value", "fixed")
	v.element(discountType, "option", "Percentage reduction").Set("value", "percent")
	discount := v.voucherNumber(form, "Discount amount ", 10000000)
	domEvents.Listen(discountType, "change", func(_ js.Value, _ []js.Value) any {
		maximum := 10000000
		if discountType.Get("value").String() == "percent" {
			maximum = 100
		}
		discount.Set("max", maximum)
		return nil
	})
	chooseStock := v.element(v.element(form, "label", "Restrict to stock (optional) "), "select", "")
	v.element(chooseStock, "option", "Any inventory variant").Set("value", "")
	chooseVariant := v.element(v.element(form, "label", "Restrict to variant "), "select", "")
	chooseVariant.Set("disabled", true)
	v.loadVoucherStock(ctx, chooseStock, chooseVariant)
	v.inventorySubmit(ctx, form, "Create voucher", inventoryVoucherPath, func() any {
		usage, usageErr := strconv.Atoi(limit.Get("value").String())
		amount, amountErr := strconv.Atoi(discount.Get("value").String())
		variantID, _ := strconv.Atoi(chooseVariant.Get("value").String())
		if usageErr != nil || amountErr != nil || (chooseStock.Get("value").String() != "" && variantID <= 0) {
			return nil
		}
		input := inventoryVoucher{Code: code.Get("value").String(), VariantID: variantID, MaxUses: usage, ExpiresOn: expires.Get("value").String()}
		if discountType.Get("value").String() == "percent" {
			input.Percent = amount
		} else {
			input.FixedMinor = int64(amount)
		}
		return input
	}, func() {
		form.Call("reset")
		chooseVariant.Set("disabled", true)
		chooseVariant.Set("textContent", "")
		v.loadVouchers(ctx)
	})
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
			v.button(v.element(v.list, "li", ""), "Retry vouchers", func(button js.Value) { button.Set("disabled", true); v.loadVouchers(ctx) })
			return
		}
		v.status.Set("textContent", "")
		if len(items) == 0 {
			v.element(v.list, "li", "No vouchers registered.")
		}
		for _, item := range items {
			discount := fmt.Sprintf("NZ$%d.%02d off", item.FixedMinor/100, item.FixedMinor%100)
			if item.Percent > 0 {
				discount = strconv.Itoa(item.Percent) + "% off"
			}
			v.element(v.list, "li", fmt.Sprintf("%s - %s, up to %d uses, valid through %s", item.Code, discount, item.MaxUses, item.ExpiresOn))
		}
	}()
}
