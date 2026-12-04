package handlerTM2Cycles

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"api-server/v2/app/appCore"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

const resource = "tm2MembershipCycles"

func Register(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2cycles.Store{DB: app.Db}}
	helpers.CapabilityRoute(router, "/tm2/membership-cycles", resource, h.list).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/membership-cycles", resource, h.create).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/membership-offers", "tm2MembershipOffers", h.offers).Methods(http.MethodGet)
}

func (h handler) offers(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	if page.Cursor {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_pagination", "Membership offers use offset pagination.")
		return
	}
	offers, info, err := h.store.Offers(r.Context(), session.UserID, page.Limit, page.Offset)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, offers, info)
}

type handler struct {
	app   *appCore.Config
	store tm2cycles.Store
}

func (h handler) authorize(w http.ResponseWriter, r *http.Request) bool {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return false
	}
	if !strings.EqualFold(session.AccessScope, "any") {
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "Membership cycle administration requires any scope.")
		return false
	}
	return true
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	cycles, info, err := h.store.List(r.Context(), page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, cycles, info)
}

func (h handler) create(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	var input struct {
		StartsOn string `json:"starts_on"`
		EndsOn   string `json:"ends_on"`
	}
	if err := helpers.DecodeJSONBody(r, &input); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid membership cycle request.")
		return
	}
	start, startErr := time.Parse(time.DateOnly, input.StartsOn)
	end, endErr := time.Parse(time.DateOnly, input.EndsOn)
	if startErr != nil || endErr != nil || start.Year() < 1 || !end.After(start) {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_dates", "Enter a start date and a later end date.")
		return
	}
	cycle, err := h.store.Create(r.Context(), start, end)
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23P01" {
		helpers.WriteError(w, http.StatusConflict, "membership_cycle_overlap", "These dates overlap an existing membership cycle.")
		return
	}
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, cycle)
}
