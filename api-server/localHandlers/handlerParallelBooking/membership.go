package handlerParallelBooking

import (
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

func (h Handler) registerMembership(router *mux.Router, base, admin string) {
	const own = "bookingV2Membership"
	const management = "bookingV2MembershipAdmin"
	helpers.CapabilityRoute(router, base, own, h.memberships).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, base+"/plans", own, h.membershipPlans).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/people", own, h.membershipPeople).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}/people", own, h.coveredPeople).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}", own, func(w http.ResponseWriter, r *http.Request) { h.confirmOrder(w, r, true) }).Methods(http.MethodPost, http.MethodDelete)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}/checkout", own, func(w http.ResponseWriter, r *http.Request) { h.checkoutOrder(w, r, true) }).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}/reconcile", own, func(w http.ResponseWriter, r *http.Request) { h.reconcileOrder(w, r, true) }).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}/quote", own, func(w http.ResponseWriter, r *http.Request) { h.orderQuoteLines(w, r, true) }).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, admin, management, h.adminMembershipPlans).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, admin+"/{id:[0-9]+}/prices", management, h.membershipPrices).Methods(http.MethodGet, http.MethodPost)
	helpers.CapabilityRoute(router, admin+"/pricing-options", management, h.pricingOptions).Methods(http.MethodGet)
}

func decodeMembership(w http.ResponseWriter, r *http.Request, item any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	return decoder.Decode(item) == nil && decoder.Decode(new(any)) == io.EOF
}

func (h Handler) memberships(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.store.MembershipOrders(r.Context(), session.UserID)
		respond(w, 200, items, err)
		return
	}
	var request parallelbooking.MembershipRequest
	valid := decodeMembership(w, r, &request)
	starts, err := time.Parse("2006-01-02", request.StartsOn)
	request.VoucherCode = strings.ToUpper(strings.TrimSpace(request.VoucherCode))
	if !valid || err != nil || starts.Year() < 1 || starts.Year() > 9998 || request.PlanID <= 0 || len(request.People) > 8 ||
		(request.VoucherCode != "" && !inventoryVoucherCode.MatchString(request.VoucherCode)) {
		helpers.WriteError(w, 400, "invalid_membership", "Choose a membership plan, date and eligible people")
		return
	}
	seen := map[int]bool{}
	for _, id := range request.People {
		if id <= 0 || seen[id] {
			helpers.WriteError(w, 400, "invalid_participants", "Choose distinct people")
			return
		}
		seen[id] = true
	}
	item, quoteErr := h.store.QuoteMembership(r.Context(), session.UserID, request)
	respondReservation(w, 201, item, quoteErr)
}

func (h Handler) membershipPlans(w http.ResponseWriter, r *http.Request) {
	if h.session(w, r) == nil {
		return
	}
	items, err := h.store.MembershipPlans(r.Context())
	respond(w, 200, items, err)
}

func (h Handler) membershipPeople(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(search)) < 2 || len([]rune(search)) > 100 || strings.ContainsRune(search, 0) {
		helpers.WriteError(w, 400, "invalid_search", "Enter two to 100 characters")
		return
	}
	items, err := h.store.MembershipPeople(r.Context(), session.UserID, search)
	respond(w, 200, items, err)
}

func (h Handler) coveredPeople(w http.ResponseWriter, r *http.Request) {
	session, id := h.ownedOrder(w, r, true)
	if session == nil {
		return
	}
	items, err := h.store.MembershipOrderPeople(r.Context(), id, session.UserID)
	respondReservation(w, 200, items, err)
}

func (h Handler) membershipAdmin(w http.ResponseWriter, r *http.Request) bool {
	session := h.session(w, r)
	if session == nil {
		return false
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Membership administration required")
		return false
	}
	return true
}

type membershipPriceWrite struct {
	EffectiveOn string `json:"effective_on"`
	AmountMinor *int64 `json:"amount_minor"`
}

func (input membershipPriceWrite) price() (parallelbooking.InventoryPrice, bool) {
	parsed, err := time.Parse("2006-01-02", input.EffectiveOn)
	if err != nil || parsed.Year() < 1 || input.AmountMinor == nil || *input.AmountMinor < 0 || *input.AmountMinor > 99999999 {
		return parallelbooking.InventoryPrice{}, false
	}
	return parallelbooking.InventoryPrice{EffectiveOn: input.EffectiveOn, AmountMinor: *input.AmountMinor}, true
}

func (h Handler) adminMembershipPlans(w http.ResponseWriter, r *http.Request) {
	if !h.membershipAdmin(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.store.MembershipPlans(r.Context())
		respond(w, 200, items, err)
		return
	}
	var input struct {
		Name       string               `json:"name"`
		Kind       string               `json:"kind"`
		AgeGroupID *int                 `json:"age_group_id"`
		Price      membershipPriceWrite `json:"price"`
	}
	valid := decodeMembership(w, r, &input)
	price, priceOK := input.Price.price()
	input.Name = strings.TrimSpace(input.Name)
	if !valid || !priceOK || len(input.Name) == 0 || len([]rune(input.Name)) > 200 || strings.ContainsRune(input.Name, 0) ||
		(input.Kind == "youth" && input.AgeGroupID == nil) || (input.AgeGroupID != nil && *input.AgeGroupID < 0) ||
		(input.Kind != "individual" && input.Kind != "couple" && input.Kind != "family" && input.Kind != "youth" && input.Kind != "life") {
		helpers.WriteError(w, 400, "invalid_plan", "Enter a plan name, coverage type, applicable age group and initial price")
		return
	}
	item, err := h.store.PublishMembershipPlan(r.Context(), parallelbooking.MembershipPlan{Name: input.Name, Kind: input.Kind, AgeGroupID: input.AgeGroupID}, price)
	respond(w, 201, item, err)
}

func (h Handler) membershipPrices(w http.ResponseWriter, r *http.Request) {
	if !h.membershipAdmin(w, r) {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.store.MembershipPrices(r.Context(), id)
		respond(w, 200, items, err)
		return
	}
	var input membershipPriceWrite
	valid := decodeMembership(w, r, &input)
	price, priceOK := input.price()
	if !valid || !priceOK {
		helpers.WriteError(w, 400, "invalid_price", "Enter a date and a price in NZ cents")
		return
	}
	err := h.store.PublishMembershipPrice(r.Context(), id, price)
	if err == parallelbooking.ErrPriceExists {
		helpers.WriteError(w, 409, "price_exists", "The price date is already in use or the plan is unavailable")
		return
	}
	respond(w, 204, nil, err)
}
