package tm2CatalogueView

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"syscall/js"

	"client1/v2/app/api"
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"github.com/shopspring/decimal"
)

var stockLabels = map[string]string{"bed_night": "Beds per night", "item_day": "Items per day", "item": "Items"}
var chargeLabels = map[string]string{"night": "Per night", "day": "Per day", "once": "One-off sale", "membership_term": "Membership term"}

type poolFields struct {
	token                int
	row, name, unit, qty js.Value
}

type rateField struct {
	ageID    int
	isMember bool
	checkbox js.Value
}

type variantFields struct {
	row, name, description, amount, unit, stockCode, data, pool js.Value
	rates                                                       []rateField
}

type productForm struct {
	view                                             *View
	form, name, description, visibility, data, group js.Value
	poolList, variantList                            js.Value
	choices                                          api.TM2CatalogueChoices
	pools                                            []*poolFields
	variants                                         []*variantFields
	serial                                           int
}

func (v *View) renderCreate(choices api.TM2CatalogueChoices) {
	f := &productForm{view: v, choices: choices}
	f.form = viewHelpers.Form(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		if f.form.Call("getAttribute", "aria-busy").String() == "true" {
			return nil
		}
		input, err := f.input()
		if err != nil {
			viewHelpers.Feedback(v.createHost, err.Error())
			return nil
		}
		v.publish(f.form, input)
		return nil
	}, v.doc, "tm2-product-form")
	var name, description, visibility, data, group js.Value
	name, f.name = viewHelpers.StringEdit("", v.doc, "Product name", "text", "tm2-product-name")
	f.name.Set("required", true)
	description, f.description = viewHelpers.StringEdit("", v.doc, "Description", "text", "tm2-product-description")
	visibility, f.visibility = f.selectField("Visibility", "tm2-product-visibility")
	f.option(f.visibility, "authenticated", "Signed-in members")
	f.option(f.visibility, "restricted", "Selected security groups")
	data, f.data = viewHelpers.StringEdit("", v.doc, "Additional data (JSON object)", "text", "tm2-product-data")
	group, f.group = f.selectField("Allowed security groups", "tm2-product-groups")
	f.group.Set("multiple", true)
	for _, choice := range viewHelpers.AlphabeticalChoices(choices.Groups, func(c api.TM2NamedChoice) string { return c.Name }) {
		f.option(f.group, strconv.Itoa(choice.ID), choice.Name)
	}
	group.Set("hidden", true)
	domEvents.Listen(f.visibility, "change", func(js.Value, []js.Value) any {
		group.Set("hidden", value(f.visibility) != "restricted")
		return nil
	})

	f.poolList = v.doc.Call("createElement", "div")
	f.variantList = v.doc.Call("createElement", "div")
	addPool := viewHelpers.Button(func(js.Value, []js.Value) any { f.addPool(true); return nil }, v.doc, "Add stock pool", "")
	addVariant := viewHelpers.Button(func(js.Value, []js.Value) any { f.addVariant(true); return nil }, v.doc, "Add variant", "")
	save := viewHelpers.SubmitButton(v.doc, "Publish product", "")
	viewHelpers.StyleButtonPrimary(save)
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		go func() {
			if (!f.form.Call("hasAttribute", "data-admin-dirty").Bool() ||
				viewHelpers.Confirm(v.root, "Discard unsaved product details?")) && f.form.Get("isConnected").Bool() {
				v.renderAdd(true)
			}
		}()
		return nil
	}, v.doc, "Cancel", "")
	viewHelpers.StyleButtonSecondary(cancel)
	f.form.Call("append", name, description, visibility, group, data, f.poolList, addPool,
		f.variantList, addVariant, viewHelpers.FormButtonRow(v.doc, save, cancel))
	f.addVariant(false)
	v.createHost.Call("appendChild", f.form)
	f.name.Call("focus")
}

func (f *productForm) selectField(label, id string) (js.Value, js.Value) {
	selectBox := f.view.doc.Call("createElement", "select")
	selectBox.Set("id", id)
	group := f.view.doc.Call("createElement", "div")
	group.Set("className", "input-group")
	group.Call("append", viewHelpers.Label(f.view.doc, label, id), selectBox)
	return group, selectBox
}

func (f *productForm) option(selectBox js.Value, key, label string) {
	option := f.view.doc.Call("createElement", "option")
	option.Set("value", key)
	option.Set("textContent", label)
	selectBox.Call("appendChild", option)
}

func (f *productForm) fields(title string) js.Value {
	row := f.view.doc.Call("createElement", "fieldset")
	legend := f.view.doc.Call("createElement", "legend")
	legend.Set("textContent", title)
	row.Call("appendChild", legend)
	return row
}

func (f *productForm) addPool(focus bool) {
	f.serial++
	pool := &poolFields{token: f.serial, row: f.fields("Stock pool")}
	prefix := fmt.Sprintf("tm2-stock-%d-", pool.token)
	var name, unit, qty js.Value
	name, pool.name = viewHelpers.StringEdit("", f.view.doc, "Pool name", "text", prefix+"name")
	unit, pool.unit = f.selectField("Stock unit", prefix+"unit")
	for _, key := range []string{"bed_night", "item_day", "item"} {
		f.option(pool.unit, key, stockLabels[key])
	}
	qty, pool.qty = viewHelpers.StringEdit("0", f.view.doc, "Quantity", "number", prefix+"quantity")
	pool.name.Set("required", true)
	pool.qty.Set("required", true)
	pool.qty.Set("min", "0")
	pool.qty.Set("step", "1")
	remove := viewHelpers.Button(func(js.Value, []js.Value) any {
		f.pools = slices.DeleteFunc(f.pools, func(other *poolFields) bool { return other == pool })
		pool.row.Call("remove")
		f.refreshPools()
		f.markDirty()
		return nil
	}, f.view.doc, "Remove stock pool", "")
	domEvents.Listen(pool.name, "change", func(js.Value, []js.Value) any { f.refreshPools(); return nil })
	pool.row.Call("append", name, unit, qty, remove)
	f.poolList.Call("appendChild", pool.row)
	f.pools = append(f.pools, pool)
	f.refreshPools()
	if focus {
		f.markDirty()
		pool.name.Call("focus")
	}
}

func (f *productForm) addVariant(focus bool) {
	f.serial++
	prefix := fmt.Sprintf("tm2-variant-%d-", f.serial)
	item := &variantFields{row: f.fields("Variant")}
	var name, description, amount, unit, stockCode, pool, data js.Value
	name, item.name = viewHelpers.StringEdit("", f.view.doc, "Variant name", "text", prefix+"name")
	description, item.description = viewHelpers.StringEdit("", f.view.doc, "Description", "text", prefix+"description")
	amount, item.amount = viewHelpers.StringEdit("", f.view.doc, "Price (NZD)", "number", prefix+"price")
	unit, item.unit = f.selectField("Charge unit", prefix+"unit")
	for _, key := range []string{"night", "day", "once", "membership_term"} {
		f.option(item.unit, key, chargeLabels[key])
	}
	pool, item.pool = f.selectField("Stock pool", prefix+"pool")
	stockCode, item.stockCode = viewHelpers.StringEdit("", f.view.doc, "Stock code", "text", prefix+"code")
	data, item.data = viewHelpers.StringEdit("", f.view.doc, "Additional data (JSON object)", "text", prefix+"data")
	item.amount.Set("step", "0.01")
	item.amount.Set("min", "0")
	for _, input := range []js.Value{item.name, item.stockCode, item.amount} {
		input.Set("required", true)
	}
	rates := f.view.doc.Call("createElement", "details")
	summary := f.view.doc.Call("createElement", "summary")
	summary.Set("textContent", "Age and membership rates")
	rates.Call("appendChild", summary)
	for _, choice := range viewHelpers.AlphabeticalChoices(f.choices.AgeGroups, func(c api.TM2NamedChoice) string { return c.Name }) {
		for _, member := range []bool{true, false} {
			label := choice.Name + " non-member"
			if member {
				label = choice.Name + " member"
			}
			field, checkbox := viewHelpers.BooleanEdit(false, f.view.doc, label, "checkbox",
				fmt.Sprintf("%srate-%d-%t", prefix, choice.ID, member))
			item.rates = append(item.rates, rateField{ageID: choice.ID, isMember: member, checkbox: checkbox})
			rates.Call("appendChild", field)
		}
	}
	remove := viewHelpers.Button(func(js.Value, []js.Value) any {
		f.variants = slices.DeleteFunc(f.variants, func(other *variantFields) bool { return other == item })
		item.row.Call("remove")
		f.markDirty()
		return nil
	}, f.view.doc, "Remove variant", "")
	item.row.Call("append", name, description, amount, unit, stockCode, pool, data, rates, remove)
	f.variantList.Call("appendChild", item.row)
	f.variants = append(f.variants, item)
	f.refreshPools()
	if focus {
		f.markDirty()
		item.name.Call("focus")
	}
}

func (f *productForm) refreshPools() {
	for _, variant := range f.variants {
		selected := value(variant.pool)
		variant.pool.Set("textContent", "")
		f.option(variant.pool, "", "Select a pool for dated stock or sales")
		for i, pool := range f.pools {
			label := strings.TrimSpace(value(pool.name))
			if label == "" {
				label = fmt.Sprintf("Stock pool %d", i+1)
			}
			f.option(variant.pool, strconv.Itoa(pool.token), label)
		}
		variant.pool.Set("value", selected)
		if variant.pool.Get("selectedIndex").Int() < 0 {
			variant.pool.Set("selectedIndex", 0)
		}
	}
}

func value(input js.Value) string { return input.Get("value").String() }

func (f *productForm) markDirty() {
	f.form.Call("setAttribute", "data-admin-dirty", "")
}

func object(input js.Value) (json.RawMessage, error) {
	raw := strings.TrimSpace(value(input))
	if raw == "" {
		return nil, nil
	}
	if raw[0] != '{' || !json.Valid([]byte(raw)) {
		return nil, errors.New("Additional data must be a valid JSON object.")
	}
	return json.RawMessage(raw), nil
}

func (f *productForm) input() (api.TM2CatalogueProduct, error) {
	product := api.TM2CatalogueProduct{Name: value(f.name), Description: value(f.description), Visibility: value(f.visibility)}
	var err error
	if product.Data, err = object(f.data); err != nil {
		return product, err
	}
	if product.Visibility == "restricted" {
		groups := f.group.Get("selectedOptions")
		for i := 0; i < groups.Length(); i++ {
			id, _ := strconv.Atoi(value(groups.Index(i)))
			product.GroupIDs = append(product.GroupIDs, id)
		}
	}
	poolNumbers := make(map[string]int, len(f.pools))
	for i, pool := range f.pools {
		quantity, err := strconv.ParseInt(value(pool.qty), 10, 32)
		if err != nil || quantity < 0 {
			return product, errors.New("Enter a whole, non-negative stock quantity.")
		}
		poolNumbers[strconv.Itoa(pool.token)] = i + 1
		product.StockPools = append(product.StockPools, api.TM2StockPool{
			Name: value(pool.name), Unit: value(pool.unit), Quantity: int32(quantity),
		})
	}
	for _, item := range f.variants {
		amount, err := decimal.NewFromString(value(item.amount))
		if err != nil || amount.IsNegative() || amount.GreaterThan(decimal.New(9223372036854775807, -2)) {
			return product, errors.New("Enter a valid non-negative price.")
		}
		minor := amount.Shift(2)
		if !minor.Equal(decimal.NewFromInt(minor.IntPart())) {
			return product, errors.New("Use at most two decimal places for prices.")
		}
		data, err := object(item.data)
		if err != nil {
			return product, err
		}
		variant := api.TM2CatalogueVariant{Name: value(item.name), Description: value(item.description),
			ChargeUnit: value(item.unit), Currency: "NZD", PriceMinor: minor.IntPart(),
			StockCode: value(item.stockCode), Data: data, PoolNumber: poolNumbers[value(item.pool)]}
		for _, rate := range item.rates {
			if rate.checkbox.Get("checked").Bool() {
				variant.Rates = append(variant.Rates, api.TM2CatalogueRate{AgeGroupID: rate.ageID, IsMember: rate.isMember})
			}
		}
		product.Variants = append(product.Variants, variant)
	}
	return product, nil
}
