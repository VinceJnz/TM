package handlerParallelBooking

import (
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var inventoryVoucherCode = regexp.MustCompile("^[A-Z0-9_-]{1,40}$")

func (h Handler) inventoryVouchers(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Voucher administration required")
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.store.ListInventoryVouchers(r.Context())
		respond(w, 200, items, err)
		return
	}
	var item parallelbooking.InventoryVoucher
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&item)
	item.Code = strings.ToUpper(strings.TrimSpace(item.Code))
	expiry, dateErr := time.Parse("2006-01-02", item.ExpiresOn)
	if err != nil || decoder.Decode(new(any)) != io.EOF || item.ID != 0 || !inventoryVoucherCode.MatchString(item.Code) ||
		dateErr != nil || expiry.Year() < 1 || item.MaxUses < 1 || item.MaxUses > 10000 || (item.VariantID != nil && *item.VariantID <= 0) ||
		(item.FixedMinor == nil) == (item.Percent == nil) || (item.FixedMinor != nil && (*item.FixedMinor < 1 || *item.FixedMinor > 10000000)) ||
		(item.Percent != nil && (*item.Percent < 1 || *item.Percent > 100)) {
		helpers.WriteError(w, 400, "invalid_voucher", "Enter a valid code, expiry, usage limit and one discount")
		return
	}
	item, err = h.store.CreateInventoryVoucher(r.Context(), item)
	if errors.Is(err, parallelbooking.ErrInventoryVoucher) {
		helpers.WriteError(w, 409, "voucher_unavailable", "The code, expiry or variant is unavailable")
		return
	}
	respond(w, 201, item, err)
}
