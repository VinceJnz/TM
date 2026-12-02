package handlerParallelBooking

import (
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
)

func (h Handler) registerTripEntry(router *mux.Router, base string) {
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/approvals", "bookingV2Organiser", h.approvalQueue).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/approvals/{order:[0-9]+}", "bookingV2Organiser", h.reviewApproval).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/trips/{id:[0-9]+}/variants", "bookingV2", h.tripEntryVariants).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/trips/{id:[0-9]+}/quote", "bookingV2", h.tripEntryQuote).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/variants", "bookingV2Organiser", h.publishTripEntry).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/variants", "bookingV2Organiser", h.organiserTripVariants).Methods(http.MethodGet)
}

func (h Handler) tripEntryVariants(w http.ResponseWriter, r *http.Request) {
	if h.session(w, r) == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	items, err := h.store.MemberTripEntryVariants(r.Context(), id)
	respond(w, 200, items, err)
}

func (h Handler) organiserTripVariants(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	items, err := h.store.OrganiserTripVariants(r.Context(), id, session.UserID, session.AccessScope == "any")
	respond(w, 200, items, err)
}

func (h Handler) publishTripEntry(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input struct {
		Name        string `json:"name"`
		AmountMinor *int64 `json:"amount_minor"`
	}
	valid := decodeMembership(w, r, &input)
	input.Name = strings.TrimSpace(input.Name)
	if !valid || len(input.Name) == 0 || len([]rune(input.Name)) > 200 || strings.ContainsRune(input.Name, 0) ||
		input.AmountMinor == nil || *input.AmountMinor < 0 || *input.AmountMinor > 99999999 {
		helpers.WriteError(w, 400, "invalid_entry_variant", "Enter a variant name and a price in NZ cents")
		return
	}
	item, err := h.store.PublishTripEntry(r.Context(), id, session.UserID, session.AccessScope == "any",
		parallelbooking.TripEntryVariant{Name: input.Name, AmountMinor: *input.AmountMinor})
	respond(w, 201, item, err)
}

func (h Handler) tripEntryQuote(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trip := helpers.RouteID(w, r)
	if trip == 0 {
		return
	}
	var input parallelbooking.TripEntryRequest
	valid := decodeMembership(w, r, &input)
	input.VoucherCode = strings.ToUpper(strings.TrimSpace(input.VoucherCode))
	if !valid || input.VariantID <= 0 || len(input.People) > 25 ||
		(input.VoucherCode != "" && !inventoryVoucherCode.MatchString(input.VoucherCode)) {
		helpers.WriteError(w, 400, "invalid_entry_quote", "Choose a valid entry variant and participants")
		return
	}
	seen := map[int]bool{}
	for _, id := range input.People {
		if id <= 0 || seen[id] {
			helpers.WriteError(w, 400, "invalid_participants", "Choose distinct people")
			return
		}
		seen[id] = true
	}
	item, err := h.store.QuoteTripEntry(r.Context(), trip, session.UserID, input)
	respondReservation(w, 201, item, err)
}

func (h Handler) approvalQueue(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trip := helpers.RouteID(w, r)
	if trip == 0 {
		return
	}
	items, err := h.store.TripApprovals(r.Context(), trip, session.UserID, session.AccessScope == "any")
	respond(w, 200, items, err)
}

func (h Handler) reviewApproval(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trip := helpers.RouteID(w, r)
	if trip == 0 {
		return
	}
	order, err := strconv.Atoi(mux.Vars(r)["order"])
	if err != nil || order <= 0 {
		helpers.WriteError(w, 400, "invalid_order", "Choose an approval request")
		return
	}
	var input struct {
		Approve *bool `json:"approve"`
	}
	if !decodeMembership(w, r, &input) || input.Approve == nil {
		helpers.WriteError(w, 400, "invalid_approval", "Choose whether to approve the request")
		return
	}
	err = h.store.ReviewTripApproval(r.Context(), trip, order, session.UserID, session.AccessScope == "any", *input.Approve)
	respondReservation(w, 204, nil, err)
}
